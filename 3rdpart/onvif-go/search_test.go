package onvif

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGetCapabilitiesProfileGExtension(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer server.Close()
	response := strings.ReplaceAll(respondCapabilitiesForTest(server.URL), serverURLPlaceholder, server.URL)
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(response))
	})

	client, err := NewClient(server.URL + "/onvif/device_service")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if err := client.Initialize(context.Background()); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if !client.SupportsRecordingSearch() || !client.SupportsReplay() {
		t.Fatalf("expected Profile G support, search=%q replay=%q", client.searchEndpoint, client.replayEndpoint)
	}
	if client.searchEndpoint != server.URL+"/search" || client.replayEndpoint != server.URL+"/replay" {
		t.Fatalf("unexpected endpoints: %q %q", client.searchEndpoint, client.replayEndpoint)
	}
}

const serverURLPlaceholder = "__SRV__"

func respondCapabilitiesForTest(_ string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<soap:Envelope xmlns:soap="http://www.w3.org/2003/05/soap-envelope">
  <soap:Body>
    <tds:GetCapabilitiesResponse xmlns:tds="http://www.onvif.org/ver10/device/wsdl">
      <tds:Capabilities>
        <tt:Extension xmlns:tt="http://www.onvif.org/ver10/schema">
          <tt:Search><tt:XAddr>` + serverURLPlaceholder + `/search</tt:XAddr><tt:MetadataSearch>false</tt:MetadataSearch></tt:Search>
          <tt:Replay><tt:XAddr>` + serverURLPlaceholder + `/replay</tt:XAddr></tt:Replay>
        </tt:Extension>
      </tds:Capabilities>
    </tds:GetCapabilitiesResponse>
  </soap:Body>
</soap:Envelope>`
}

func TestRecordingSearchAndReplay(t *testing.T) {
	searchHandler := func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch {
		case strings.Contains(string(body), "FindRecordings>"):
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<soap:Envelope xmlns:soap="http://www.w3.org/2003/05/soap-envelope">
 <soap:Body>
  <tse:FindRecordingsResponse xmlns:tse="http://www.onvif.org/ver10/search/wsdl">
   <tse:SearchToken>SEARCH1</tse:SearchToken>
  </tse:FindRecordingsResponse>
 </soap:Body>
</soap:Envelope>`))
		case strings.Contains(string(body), "GetRecordingSearchResults>"):
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<soap:Envelope xmlns:soap="http://www.w3.org/2003/05/soap-envelope">
 <soap:Body>
  <tse:GetRecordingSearchResultsResponse xmlns:tse="http://www.onvif.org/ver10/search/wsdl">
   <tse:ResultList>
    <tt:SearchState xmlns:tt="http://www.onvif.org/ver10/schema">Completed</tt:SearchState>
    <tt:RecordingInformation xmlns:tt="http://www.onvif.org/ver10/schema">
     <tt:RecordingToken>REC1</tt:RecordingToken>
     <tt:Source>
      <tt:SourceId>vs_1</tt:SourceId>
      <tt:Name>Camera 1</tt:Name>
      <tt:VideoSourceToken>vs_1</tt:VideoSourceToken>
     </tt:Source>
     <tt:EarliestRecording>2024-01-02T00:00:00Z</tt:EarliestRecording>
     <tt:LatestRecording>2024-01-03T00:00:00Z</tt:LatestRecording>
     <tt:Track>
      <tt:TrackToken>VIDEO</tt:TrackToken>
      <tt:TrackType>Video</tt:TrackType>
      <tt:DataFrom>2024-01-02T00:00:00Z</tt:DataFrom>
      <tt:DataTo>2024-01-03T00:00:00Z</tt:DataTo>
     </tt:Track>
     <tt:RecordingStatus>Recording</tt:RecordingStatus>
    </tt:RecordingInformation>
   </tse:ResultList>
  </tse:GetRecordingSearchResultsResponse>
 </soap:Body>
</soap:Envelope>`))
		case strings.Contains(string(body), "EndSearch>"):
			_, _ = w.Write([]byte(`<soap:Envelope xmlns:soap="http://www.w3.org/2003/05/soap-envelope"><soap:Body><tse:EndSearchResponse xmlns:tse="http://www.onvif.org/ver10/search/wsdl"/></soap:Body></soap:Envelope>`))
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}
	searchSrv := httptest.NewServer(http.HandlerFunc(searchHandler))
	defer searchSrv.Close()

	replaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<soap:Envelope xmlns:soap="http://www.w3.org/2003/05/soap-envelope">
 <soap:Body>
  <trp:GetReplayUriResponse xmlns:trp="http://www.onvif.org/ver10/replay/wsdl">
   <trp:Uri>rtsp://10.0.0.9:554/rec/1</trp:Uri>
  </trp:GetReplayUriResponse>
 </soap:Body>
</soap:Envelope>`))
	}))
	defer replaySrv.Close()

	client, err := NewClient("http://127.0.0.1/onvif/device_service")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	client.searchEndpoint = searchSrv.URL
	client.replayEndpoint = replaySrv.URL

	ctx := context.Background()
	token, err := client.FindRecordings(ctx, SearchScope{IncludedSources: []string{"vs_1"}}, 100, 10*time.Second)
	if err != nil || token != "SEARCH1" {
		t.Fatalf("FindRecordings: token=%q err=%v", token, err)
	}
	res, err := client.GetRecordingSearchResults(ctx, token, 1, 100, time.Second)
	if err != nil {
		t.Fatalf("GetRecordingSearchResults: %v", err)
	}
	if res.SearchState != "Completed" || len(res.Recordings) != 1 {
		t.Fatalf("unexpected result: %+v", res)
	}
	rec := res.Recordings[0]
	if rec.RecordingToken != "REC1" || rec.Source.VideoSourceToken != "vs_1" {
		t.Fatalf("unexpected recording: %+v", rec)
	}
	if len(rec.Tracks) != 1 || rec.Tracks[0].TrackType != "Video" || rec.Tracks[0].DataFrom == "" {
		t.Fatalf("unexpected tracks: %+v", rec.Tracks)
	}
	if err := client.EndSearch(ctx, token); err != nil {
		t.Fatalf("EndSearch: %v", err)
	}
	uri, err := client.GetReplayUri(ctx, rec.RecordingToken)
	if err != nil || uri != "rtsp://10.0.0.9:554/rec/1" {
		t.Fatalf("GetReplayUri: uri=%q err=%v", uri, err)
	}
}
