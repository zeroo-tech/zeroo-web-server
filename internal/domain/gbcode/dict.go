package gbcode

// Option 国标编码字典项（编码 + 名称 + 备注）。
type Option struct {
	Code string `json:"code"`
	Name string `json:"name"`
	Note string `json:"note,omitempty"`
}

// 编码场景（前端生成器按场景决定类型段可选范围与锁定）。
const (
	ScenePlatform = "platform" // 平台国标编号（200-211）
	SceneBusiness = "business" // 业务分组根（215）
	SceneVirtual  = "virtual"  // 虚拟组织子分组（216）
	SceneDevice   = "device"   // 设备 / 通道（111-143）
)

// industryDict 行业编码对照表（GB/T 28181 附录 D.3 / 2022 E.2）。
var industryDict = []Option{
	{Code: "00", Name: "社会治安路面接入", Note: "包括城市路面、商业街、公共区域、重点区域"},
	{Code: "01", Name: "社会治安社区接入", Note: "包括社区、楼宇、网吧等"},
	{Code: "02", Name: "社会治安内部接入", Note: "包括公安办公楼、留置室等"},
	{Code: "03", Name: "社会治安其他接入"},
	{Code: "04", Name: "交通路面接入", Note: "包括城市主要干道、国道、高速交通状况监视"},
	{Code: "05", Name: "交通卡口接入", Note: "包括交叉路口、“电子警察”关口、收费站等"},
	{Code: "06", Name: "交通内部接入", Note: "包括交管办公楼等"},
	{Code: "07", Name: "交通其他接入"},
	{Code: "08", Name: "城市管理接入"},
	{Code: "09", Name: "卫生环保接入"},
	{Code: "10", Name: "商检海关接入"},
	{Code: "11", Name: "教育部门接入"},
	{Code: "12", Name: "民航接入"},
	{Code: "13", Name: "铁路接入"},
	{Code: "14", Name: "航运接入"},
	{Code: "40", Name: "农、林、牧、渔业接入"},
	{Code: "41", Name: "采矿业接入"},
	{Code: "42", Name: "制造业接入"},
	{Code: "43", Name: "电力、热力、燃气及水生产和供应业接入"},
	{Code: "44", Name: "建筑业接入"},
	{Code: "45", Name: "批发和零售业接入"},
	{Code: "46", Name: "交通运输、仓储和邮政业接入"},
	{Code: "47", Name: "住宿和餐饮业接入"},
	{Code: "48", Name: "信息传输、软件和信息技术服务业接入"},
	{Code: "49", Name: "金融业接入"},
	{Code: "50", Name: "房地产业接入"},
	{Code: "51", Name: "租赁和商务服务业接入"},
	{Code: "52", Name: "科学研究和技术服务业接入"},
	{Code: "53", Name: "水利、环境和公共设施管理业接入"},
	{Code: "54", Name: "居民服务、修理和其他服务业接入"},
	{Code: "55", Name: "教育接入"},
	{Code: "56", Name: "卫生和社会工作接入"},
	{Code: "57", Name: "文化、体育和娱乐业接入"},
	{Code: "58", Name: "公共管理、社会保障和社会组织接入"},
	{Code: "59", Name: "国际组织接入"},
	{Code: "90", Name: "自定义", Note: "90–99 自定义"},
}

// deviceTypeDict 前端设备 / 外围设备类型（111-143，GB/T 28181 2022 E.1）。
var deviceTypeDict = []Option{
	{Code: "111", Name: "DVR"},
	{Code: "112", Name: "视频服务器"},
	{Code: "113", Name: "编码器"},
	{Code: "114", Name: "解码器"},
	{Code: "115", Name: "视频切换矩阵"},
	{Code: "116", Name: "音频切换矩阵"},
	{Code: "117", Name: "报警控制器"},
	{Code: "118", Name: "网络视频录像机（NVR）"},
	{Code: "119", Name: "预留"},
	{Code: "120", Name: "在线视频图像信息采集系统"},
	{Code: "121", Name: "视频卡口"},
	{Code: "122", Name: "多目设备"},
	{Code: "123", Name: "停车场出入口控制设备"},
	{Code: "124", Name: "人员出入口控制设备"},
	{Code: "125", Name: "安检设备"},
	{Code: "130", Name: "混合硬盘录像机（HVR）"},
	{Code: "131", Name: "摄像机"},
	{Code: "132", Name: "网络摄像机（IPC）"},
	{Code: "133", Name: "显示器"},
	{Code: "134", Name: "报警输入设备"},
	{Code: "135", Name: "报警输出设备"},
	{Code: "136", Name: "语音输入设备"},
	{Code: "137", Name: "语音输出设备"},
	{Code: "138", Name: "移动传输设备"},
	{Code: "139", Name: "其他外围设备"},
	{Code: "140", Name: "报警输出设备（继电器/触发器）"},
	{Code: "141", Name: "道闸"},
	{Code: "142", Name: "智能门"},
	{Code: "143", Name: "凭证识别单元"},
}

// platformTypeDict 平台设备类型（200-211，主编号用 200）。
var platformTypeDict = []Option{
	{Code: "200", Name: "中心信令控制服务器", Note: "平台主编号推荐"},
	{Code: "201", Name: "Web 应用服务器"},
	{Code: "202", Name: "媒体分发服务器"},
	{Code: "203", Name: "代理服务器"},
	{Code: "204", Name: "安全服务器"},
	{Code: "205", Name: "报警服务器"},
	{Code: "206", Name: "数据库服务器"},
	{Code: "207", Name: "GIS 服务器"},
	{Code: "208", Name: "管理服务器"},
	{Code: "209", Name: "接入网关"},
	{Code: "210", Name: "媒体存储服务器"},
	{Code: "211", Name: "信令安全路由网关"},
}

// networkDict 网络标识（第 14 位，GB/T 28181 2022 E.1）。
var networkDict = []Option{
	{Code: "0", Name: "公安视频传输网"},
	{Code: "1", Name: "公安视频传输网"},
	{Code: "2", Name: "行业专网"},
	{Code: "3", Name: "政法信息网"},
	{Code: "4", Name: "公安移动信息网"},
	{Code: "5", Name: "公安信息网"},
	{Code: "6", Name: "电子政务外网"},
	{Code: "7", Name: "互联网等公共网络"},
	{Code: "8", Name: "专线"},
	{Code: "9", Name: "预留"},
}

// IndustryDict 行业编码字典。
func IndustryDict() []Option { return industryDict }

// DeviceTypeDict 设备 / 通道类型编码字典（111-143）。
func DeviceTypeDict() []Option { return deviceTypeDict }

// PlatformTypeDict 平台设备类型编码字典（200-211）。
func PlatformTypeDict() []Option { return platformTypeDict }

// NetworkDict 网络标识字典。
func NetworkDict() []Option { return networkDict }

// GroupTypeDict 分组节点类型字典（215 业务分组 / 216 虚拟组织）。
func GroupTypeDict() []Option {
	return []Option{
		{Code: TypeBusiness, Name: "业务分组"},
		{Code: TypeVirtualOrg, Name: "虚拟组织"},
	}
}

func inDict(dict []Option, code string) bool {
	for _, o := range dict {
		if o.Code == code {
			return true
		}
	}
	return false
}

// ValidIndustry 行业编码是否在国标字典内。
func ValidIndustry(code string) bool { return inDict(industryDict, code) }

// ValidNetwork 网络标识是否在国标字典内。
func ValidNetwork(code string) bool { return inDict(networkDict, code) }

// ValidDeviceType 是否设备 / 通道类型（111-143）。
func ValidDeviceType(code string) bool { return inDict(deviceTypeDict, code) }

// ValidPlatformType 是否平台设备类型（200-211）。
func ValidPlatformType(code string) bool { return inDict(platformTypeDict, code) }

// TypeName 按字典返回类型编码名称；未知返回空串。
func TypeName(code string) string {
	for _, dict := range [][]Option{deviceTypeDict, platformTypeDict, GroupTypeDict()} {
		for _, o := range dict {
			if o.Code == code {
				return o.Name
			}
		}
	}
	return ""
}

// IndustryName 行业编码名称；未知返回空串。
func IndustryName(code string) string {
	for _, o := range industryDict {
		if o.Code == code {
			return o.Name
		}
	}
	return ""
}

// NetworkName 网络标识名称；未知返回空串。
func NetworkName(code string) string {
	for _, o := range networkDict {
		if o.Code == code {
			return o.Name
		}
	}
	return ""
}
