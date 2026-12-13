package gbcode

// SeqRepository 国标编码序号仓储：按前缀原子取下一个序号（并发安全）。
// 前缀 = 中心(8) + 行业(2) + 类型(3) + 网络(1)，共 14 位。
type SeqRepository interface {
	NextSeq(prefix string) (int64, error)
}
