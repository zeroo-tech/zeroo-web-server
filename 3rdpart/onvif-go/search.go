package onvif

import (
	"context"
	"encoding/xml"
	"fmt"
	"time"

	"zweb-server/3rdpart/onvif-go/internal/soap"
)

// ONVIF Profile G：Recording Search（录像检索）与 Replay（回放取 URI）客户端。
// 规范：ver10/search.wsdl、ver10/replay.wsdl；时间均为 UTC（带 Z）。

const (
	searchNamespace = "http://www.onvif.org/ver10/search/wsdl"
	replayNamespace = "http://www.onvif.org/ver10/replay/wsdl"
)

// SearchScope 检索范围（空 = 全部录像）。SourceId 为录像源标识（创建录像时由设备/客户端写入）。
type SearchScope struct {
	// IncludedSources SourceId 列表，只检索这些源（tt:IncludedSources/tt:Token）。
	IncludedSources []string
	// IncludedRecordings RecordingToken 列表，只检索这些录像。
	IncludedRecordings []string
	// RecordingInformationFilter 对 RecordingInformation 结构的 XPath 过滤。
	RecordingInformationFilter string
}

// RecordingSource 录像来源信息。
type RecordingSource struct {
	SourceID         string
	Name             string
	Location         string
	Description      string
	Address          string
	VideoSourceToken string // 新版设备可能给出对应视频源 token（用于通道匹配）
}

// TrackInformation 录像中的轨道信息。DataFrom/DataTo 为该轨道最早/最新数据时间。
type TrackInformation struct {
	TrackToken  string
	TrackType   string // Video / Audio / Metadata
	Description string
	DataFrom    string
	DataTo      string
}

// RecordingInformation 一个录像（通常对应 NVR 一路通道）的信息。
type RecordingInformation struct {
	RecordingToken    string
	Source            RecordingSource
	EarliestRecording string
	LatestRecording   string
	Content           string
	Tracks            []TrackInformation
	RecordingStatus   string
}

// RecordingSummary 全部录像概览。
type RecordingSummary struct {
	DataFrom         string
	DataUntil        string
	NumberRecordings int
}

// FindRecordingResultList FindRecordings 会话的结果列表。
type FindRecordingResultList struct {
	SearchState string // Searching / Completed
	Recordings  []RecordingInformation
}

func (c *Client) getSearchEndpoint() string {
	if c.searchEndpoint != "" {
		return c.searchEndpoint
	}
	return c.endpoint
}

func (c *Client) getReplayEndpoint() string {
	if c.replayEndpoint != "" {
		return c.replayEndpoint
	}
	return c.endpoint
}

// SupportsRecordingSearch 设备是否声明了 Recording Search 服务（Profile G）。
func (c *Client) SupportsRecordingSearch() bool { return c.searchEndpoint != "" }

// SupportsReplay 设备是否声明了 Replay 服务（Profile G）。
func (c *Client) SupportsReplay() bool { return c.replayEndpoint != "" }

// FindRecordings 开始检索会话，返回 SearchToken。keepAlive 为会话保活时长。
func (c *Client) FindRecordings(ctx context.Context, scope SearchScope, maxMatches int, keepAlive time.Duration) (string, error) {
	type sourceRef struct {
		Token string `xml:"tt:Token"`
	}
	type scopeXML struct {
		Sources    []sourceRef `xml:"tt:IncludedSources,omitempty"`
		Recordings []string    `xml:"tt:IncludedRecordings,omitempty"`
		Filter     string      `xml:"tt:RecordingInformationFilter,omitempty"`
	}
	type reqXML struct {
		XMLName    xml.Name `xml:"tse:FindRecordings"`
		XmlnsTse   string   `xml:"xmlns:tse,attr"`
		XmlnsTt    string   `xml:"xmlns:tt,attr"`
		Scope      scopeXML `xml:"tse:Scope"`
		MaxMatches int      `xml:"tse:MaxMatches,omitempty"`
		KeepAlive  string   `xml:"tse:KeepAliveTime"`
	}
	type respXML struct {
		XMLName     xml.Name `xml:"FindRecordingsResponse"`
		SearchToken string   `xml:"SearchToken"`
	}

	if keepAlive <= 0 {
		keepAlive = 10 * time.Second
	}
	sources := make([]sourceRef, 0, len(scope.IncludedSources))
	for _, s := range scope.IncludedSources {
		sources = append(sources, sourceRef{Token: s})
	}
	req := reqXML{
		XmlnsTse:   searchNamespace,
		XmlnsTt:    "http://www.onvif.org/ver10/schema",
		Scope:      scopeXML{Sources: sources, Recordings: scope.IncludedRecordings, Filter: scope.RecordingInformationFilter},
		MaxMatches: maxMatches,
		KeepAlive:  durationXML(keepAlive),
	}
	var resp respXML
	if err := c.soapCall(ctx, c.getSearchEndpoint(), req, &resp); err != nil {
		return "", fmt.Errorf("FindRecordings failed: %w", err)
	}
	return resp.SearchToken, nil
}

// GetRecordingSearchResults 拉取一次检索结果（可能阻塞至 WaitTime）。false 表示该请求已达设备最大阻塞。
func (c *Client) GetRecordingSearchResults(ctx context.Context, searchToken string, minResults, maxResults int, wait time.Duration) (*FindRecordingResultList, error) {
	type reqXML struct {
		XMLName     xml.Name `xml:"tse:GetRecordingSearchResults"`
		XmlnsTse    string   `xml:"xmlns:tse,attr"`
		XmlnsTt     string   `xml:"xmlns:tt,attr"`
		SearchToken string   `xml:"tse:SearchToken"`
		MinResults  int      `xml:"tse:MinResults,omitempty"`
		MaxResults  int      `xml:"tse:MaxResults,omitempty"`
		WaitTime    string   `xml:"tse:WaitTime,omitempty"`
	}
	type trackXML struct {
		TrackToken  string `xml:"TrackToken"`
		TrackType   string `xml:"TrackType"`
		Description string `xml:"Description"`
		DataFrom    string `xml:"DataFrom"`
		DataTo      string `xml:"DataTo"`
	}
	type recXML struct {
		RecordingToken string `xml:"RecordingToken"`
		Source         struct {
			SourceID         string `xml:"SourceId"`
			Name             string `xml:"Name"`
			Location         string `xml:"Location"`
			Description      string `xml:"Description"`
			Address          string `xml:"Address"`
			VideoSourceToken string `xml:"VideoSourceToken"`
		} `xml:"Source"`
		EarliestRecording string     `xml:"EarliestRecording"`
		LatestRecording   string     `xml:"LatestRecording"`
		Content           string     `xml:"Content"`
		Tracks            []trackXML `xml:"Track"`
		RecordingStatus   string     `xml:"RecordingStatus"`
	}
	type respXML struct {
		XMLName xml.Name `xml:"GetRecordingSearchResultsResponse"`
		Result  struct {
			SearchState string   `xml:"SearchState"`
			Recordings  []recXML `xml:"RecordingInformation"`
		} `xml:"ResultList"`
	}

	req := reqXML{
		XmlnsTse:    searchNamespace,
		XmlnsTt:     "http://www.onvif.org/ver10/schema",
		SearchToken: searchToken,
		MinResults:  minResults,
		MaxResults:  maxResults,
	}
	if wait > 0 {
		req.WaitTime = durationXML(wait)
	}
	var resp respXML
	if err := c.soapCall(ctx, c.getSearchEndpoint(), req, &resp); err != nil {
		return nil, fmt.Errorf("GetRecordingSearchResults failed: %w", err)
	}
	out := &FindRecordingResultList{SearchState: resp.Result.SearchState}
	for _, r := range resp.Result.Recordings {
		info := RecordingInformation{
			RecordingToken: r.RecordingToken,
			Source: RecordingSource{
				SourceID: r.Source.SourceID, Name: r.Source.Name, Location: r.Source.Location,
				Description: r.Source.Description, Address: r.Source.Address,
				VideoSourceToken: r.Source.VideoSourceToken,
			},
			EarliestRecording: r.EarliestRecording,
			LatestRecording:   r.LatestRecording,
			Content:           r.Content,
			RecordingStatus:   r.RecordingStatus,
		}
		for _, t := range r.Tracks {
			info.Tracks = append(info.Tracks, TrackInformation{
				TrackToken: t.TrackToken, TrackType: t.TrackType,
				Description: t.Description, DataFrom: t.DataFrom, DataTo: t.DataTo,
			})
		}
		out.Recordings = append(out.Recordings, info)
	}
	return out, nil
}

// EndSearch 结束检索会话。
func (c *Client) EndSearch(ctx context.Context, searchToken string) error {
	type reqXML struct {
		XMLName     xml.Name `xml:"tse:EndSearch"`
		XmlnsTse    string   `xml:"xmlns:tse,attr"`
		SearchToken string   `xml:"tse:SearchToken"`
	}
	type respXML struct {
		XMLName xml.Name `xml:"EndSearchResponse"`
	}
	req := reqXML{XmlnsTse: searchNamespace, SearchToken: searchToken}
	var resp respXML
	if err := c.soapCall(ctx, c.getSearchEndpoint(), req, &resp); err != nil {
		return fmt.Errorf("EndSearch failed: %w", err)
	}
	return nil
}

// GetRecordingSummary 获取全部录像概览（时间范围 + 录像数）。
func (c *Client) GetRecordingSummary(ctx context.Context) (*RecordingSummary, error) {
	type reqXML struct {
		XMLName  xml.Name `xml:"tse:GetRecordingSummary"`
		XmlnsTse string   `xml:"xmlns:tse,attr"`
	}
	type respXML struct {
		XMLName xml.Name `xml:"GetRecordingSummaryResponse"`
		Summary struct {
			DataFrom         string `xml:"DataFrom"`
			DataUntil        string `xml:"DataUntil"`
			NumberRecordings int    `xml:"NumberRecordings"`
		} `xml:"Summary"`
	}
	req := reqXML{XmlnsTse: searchNamespace}
	var resp respXML
	if err := c.soapCall(ctx, c.getSearchEndpoint(), req, &resp); err != nil {
		return nil, fmt.Errorf("GetRecordingSummary failed: %w", err)
	}
	return &RecordingSummary{
		DataFrom: resp.Summary.DataFrom, DataUntil: resp.Summary.DataUntil,
		NumberRecordings: resp.Summary.NumberRecordings,
	}, nil
}

// GetReplayUri 获取某录像的回放 RTSP 地址（Profile G Replay 服务）。
func (c *Client) GetReplayUri(ctx context.Context, recordingToken string) (string, error) {
	type transportXML struct {
		Protocols []string `xml:"tt:Protocol"`
	}
	type streamSetupXML struct {
		Stream    string       `xml:"tt:Stream"`
		Transport transportXML `xml:"tt:Transport"`
	}
	type reqXML struct {
		XMLName        xml.Name       `xml:"trp:GetReplayUri"`
		XmlnsTrp       string         `xml:"xmlns:trp,attr"`
		XmlnsTt        string         `xml:"xmlns:tt,attr"`
		StreamSetup    streamSetupXML `xml:"trp:StreamSetup"`
		RecordingToken string         `xml:"trp:RecordingToken"`
	}
	type respXML struct {
		XMLName xml.Name `xml:"GetReplayUriResponse"`
		Uri     string   `xml:"Uri"`
	}
	req := reqXML{
		XmlnsTrp: replayNamespace,
		XmlnsTt:  "http://www.onvif.org/ver10/schema",
		StreamSetup: streamSetupXML{
			Stream:    "RTP-Unicast",
			Transport: transportXML{Protocols: []string{"RTSP", "TCP"}},
		},
		RecordingToken: recordingToken,
	}
	var resp respXML
	if err := c.soapCall(ctx, c.getReplayEndpoint(), req, &resp); err != nil {
		return "", fmt.Errorf("GetReplayUri failed: %w", err)
	}
	if resp.Uri == "" {
		return "", fmt.Errorf("GetReplayUri returned empty URI")
	}
	return resp.Uri, nil
}

// soapCall 统一走 Digest/Basic 认证的 SOAP 调用。
func (c *Client) soapCall(ctx context.Context, endpoint string, req, resp interface{}) error {
	username, password := c.GetCredentials()
	soapClient := soap.NewClient(c.httpClient, username, password)
	return soapClient.Call(ctx, endpoint, "", req, resp)
}

// durationXML 生成 xs:duration（秒级，如 PT10S）。
func durationXML(d time.Duration) string {
	sec := int(d / time.Second)
	if sec <= 0 {
		sec = 1
	}
	return fmt.Sprintf("PT%dS", sec)
}
