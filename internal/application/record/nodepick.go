package record

import (
	"hash/fnv"
	"sort"

	domainmedia "zweb-server/internal/domain/media"
)

// nodeFailThreshold 同一计划通道在当前存储节点上连续失败达到该次数后，才迁到另一节点。
const nodeFailThreshold = 3

// storageNodeScore 存储节点负载打分：是否满槽 + 容量利用率（0~1，越小越空闲）。
// 槽位/容量信息缺失（为 0）视为未知，不判满、利用率按 0。
func storageNodeScore(n *domainmedia.Node) (full bool, recordTasks int, util float64) {
	full = n.Slots > 0 && n.FreeSlots <= 0
	recordTasks = n.RecordTasks
	switch {
	case n.CapacityGB > 0:
		util = float64(n.UsedGB) / float64(n.CapacityGB)
	case n.Slots > 0:
		util = float64(n.Slots-n.FreeSlots) / float64(n.Slots)
	}
	if util < 0 {
		util = 0
	}
	return full, recordTasks, util
}

// keyHash 按 (通道键, 节点标识) 哈希，用于利用率相同时的稳定打散。
func keyHash(key, nodeID string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(key))
	_, _ = h.Write([]byte("|"))
	_, _ = h.Write([]byte(nodeID))
	return h.Sum64()
}

// pickStorageNodeFor 选在线可用存储节点（最小连接数 + 容量 + 亲和）：
//   - 在线、具备存储能力（storage/all）且 HTTP 端口有效；优先排除已满槽的节点（全满则仍参与）；
//   - 活跃录制任务数（心跳上报 recordTasks）少者优先；
//   - 任务数并列时容量利用率低者优先；
//   - 再并列按 (通道键, 节点标识) 哈希打散，同一通道稳定落在同一节点。
//
// excludeNodeID 非空时优先避开（换节点用）；没有其它可用节点时退回原节点。
func pickStorageNodeFor(nodes []*domainmedia.Node, key, excludeNodeID string) *domainmedia.Node {
	cand := make([]*domainmedia.Node, 0, len(nodes))
	for _, n := range nodes {
		if n != nil && n.Online && n.SupportsStorage() && n.HTTPPort > 0 {
			cand = append(cand, n)
		}
	}
	if excludeNodeID != "" && len(cand) > 1 {
		rest := make([]*domainmedia.Node, 0, len(cand))
		for _, n := range cand {
			if n.NodeID != excludeNodeID {
				rest = append(rest, n)
			}
		}
		if len(rest) > 0 {
			cand = rest
		}
	}
	if len(cand) == 0 {
		return nil
	}
	withFree := make([]*domainmedia.Node, 0, len(cand))
	for _, n := range cand {
		if full, _, _ := storageNodeScore(n); !full {
			withFree = append(withFree, n)
		}
	}
	if len(withFree) > 0 {
		cand = withFree
	}
	sort.SliceStable(cand, func(i, j int) bool {
		_, ti, ui := storageNodeScore(cand[i])
		_, tj, uj := storageNodeScore(cand[j])
		if ti != tj {
			return ti < tj
		}
		if ui != uj {
			return ui < uj
		}
		return keyHash(key, cand[i].NodeID) < keyHash(key, cand[j].NodeID)
	})
	return cand[0]
}
