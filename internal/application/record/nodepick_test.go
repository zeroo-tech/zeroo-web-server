package record

import (
	"testing"

	domainmedia "zweb-server/internal/domain/media"
)

func TestPickStorageNodeFor(t *testing.T) {
	a := &domainmedia.StorageNode{NodeID: "a", Online: true, HTTPPort: 8080, CapacityGB: 100, UsedGB: 80, Slots: 100, FreeSlots: 20}
	b := &domainmedia.StorageNode{NodeID: "b", Online: true, HTTPPort: 8080, CapacityGB: 100, UsedGB: 20, Slots: 100, FreeSlots: 80}
	off := &domainmedia.StorageNode{NodeID: "off", Online: false, HTTPPort: 8080}

	// 利用率低的优先，离线节点不参与。
	if n := pickStorageNodeFor([]*domainmedia.StorageNode{a, b, off}, "k1", ""); n == nil || n.NodeID != "b" {
		t.Fatalf("应选利用率低的 b，实际 %+v", n)
	}

	// 满槽节点让位给有空槽的。
	full := &domainmedia.StorageNode{NodeID: "full", Online: true, HTTPPort: 8080, CapacityGB: 100, UsedGB: 1, Slots: 10, FreeSlots: 0}
	if n := pickStorageNodeFor([]*domainmedia.StorageNode{full, b}, "k1", ""); n == nil || n.NodeID != "b" {
		t.Fatalf("应跳过满槽节点，实际 %+v", n)
	}

	// 利用率并列按哈希亲和：同键稳定、换键可打散；exclude 时换到另一台。
	x := &domainmedia.StorageNode{NodeID: "x", Online: true, HTTPPort: 8080}
	y := &domainmedia.StorageNode{NodeID: "y", Online: true, HTTPPort: 8080}
	nodes := []*domainmedia.StorageNode{x, y}
	first := pickStorageNodeFor(nodes, "same-key", "")
	again := pickStorageNodeFor(nodes, "same-key", "")
	if first == nil || again == nil || first.NodeID != again.NodeID {
		t.Fatalf("同键应稳定落同一节点: %v %v", first, again)
	}
	other := pickStorageNodeFor(nodes, "same-key", first.NodeID)
	if other == nil || other.NodeID == first.NodeID {
		t.Fatalf("exclude 后应换到另一节点，实际 %+v", other)
	}

	if n := pickStorageNodeFor([]*domainmedia.StorageNode{off}, "k", ""); n != nil {
		t.Fatalf("无在线节点应返回 nil，实际 %+v", n)
	}
}
