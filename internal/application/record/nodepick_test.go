package record

import (
	"testing"

	domainmedia "zweb-server/internal/domain/media"
)

func TestPickStorageNodeFor(t *testing.T) {
	st := domainmedia.NodeTypeStorage
	a := &domainmedia.Node{NodeID: "a", Type: st, Online: true, HTTPPort: 8080, CapacityGB: 100, UsedGB: 80, Slots: 100, FreeSlots: 20}
	b := &domainmedia.Node{NodeID: "b", Type: st, Online: true, HTTPPort: 8080, CapacityGB: 100, UsedGB: 20, Slots: 100, FreeSlots: 80}
	off := &domainmedia.Node{NodeID: "off", Type: st, Online: false, HTTPPort: 8080}

	// 利用率低的优先，离线节点不参与。
	if n := pickStorageNodeFor([]*domainmedia.Node{a, b, off}, "k1", ""); n == nil || n.NodeID != "b" {
		t.Fatalf("应选利用率低的 b，实际 %+v", n)
	}

	// 满槽节点让位给有空槽的。
	full := &domainmedia.Node{NodeID: "full", Type: st, Online: true, HTTPPort: 8080, CapacityGB: 100, UsedGB: 1, Slots: 10, FreeSlots: 0}
	if n := pickStorageNodeFor([]*domainmedia.Node{full, b}, "k1", ""); n == nil || n.NodeID != "b" {
		t.Fatalf("应跳过满槽节点，实际 %+v", n)
	}

	// 非存储能力节点（media）不参与存储选路。
	media := &domainmedia.Node{NodeID: "media", Type: domainmedia.NodeTypeMedia, Online: true, HTTPPort: 8080}
	if n := pickStorageNodeFor([]*domainmedia.Node{media}, "k", ""); n != nil {
		t.Fatalf("media 节点不应被选为存储节点，实际 %+v", n)
	}

	// 活跃录制任务数少者优先（容量利用率相同）。
	busy := &domainmedia.Node{NodeID: "busy", Type: st, Online: true, HTTPPort: 8080, CapacityGB: 100, UsedGB: 10, RecordTasks: 8}
	idle := &domainmedia.Node{NodeID: "idle", Type: st, Online: true, HTTPPort: 8080, CapacityGB: 100, UsedGB: 10, RecordTasks: 1}
	if n := pickStorageNodeFor([]*domainmedia.Node{busy, idle}, "k", ""); n == nil || n.NodeID != "idle" {
		t.Fatalf("应选录制任务更少的 idle，实际 %+v", n)
	}

	// 利用率并列按哈希亲和：同键稳定、换键可打散；exclude 时换到另一台。
	x := &domainmedia.Node{NodeID: "x", Type: st, Online: true, HTTPPort: 8080}
	y := &domainmedia.Node{NodeID: "y", Type: st, Online: true, HTTPPort: 8080}
	nodes := []*domainmedia.Node{x, y}
	first := pickStorageNodeFor(nodes, "same-key", "")
	again := pickStorageNodeFor(nodes, "same-key", "")
	if first == nil || again == nil || first.NodeID != again.NodeID {
		t.Fatalf("同键应稳定落同一节点: %v %v", first, again)
	}
	other := pickStorageNodeFor(nodes, "same-key", first.NodeID)
	if other == nil || other.NodeID == first.NodeID {
		t.Fatalf("exclude 后应换到另一节点，实际 %+v", other)
	}

	if n := pickStorageNodeFor([]*domainmedia.Node{off}, "k", ""); n != nil {
		t.Fatalf("无在线节点应返回 nil，实际 %+v", n)
	}
}
