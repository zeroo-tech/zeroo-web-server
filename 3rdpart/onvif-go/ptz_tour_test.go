package onvif

import (
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestXSDurationRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		d    time.Duration
		want string
	}{
		{10 * time.Second, "PT10S"},
		{90 * time.Second, "PT90S"},
		{time.Hour, "PT3600S"},
	} {
		if got := formatXSDuration(tc.d); got != tc.want {
			t.Fatalf("formatXSDuration(%v) = %q, want %q", tc.d, got, tc.want)
		}
		if got, ok := parseXSDuration(tc.want); !ok || got != tc.d {
			t.Fatalf("parseXSDuration(%q) = %v,%v", tc.want, got, ok)
		}
	}
	if _, ok := parseXSDuration("garbage"); ok {
		t.Fatal("should not parse garbage")
	}
}

func TestPresetTourXMLRoundTrip(t *testing.T) {
	tour := &PresetTour{
		Token: "T1", Name: "夜间巡航", AutoStart: true, Direction: "Forward",
		Spots: []PresetTourSpot{
			{PresetToken: "1", StayTime: 15 * time.Second,
				Speed: &PTZSpeed{PanTilt: &Vector2D{X: 0.5, Y: 0.5}}},
			{PresetToken: "2", StayTime: 30 * time.Second},
		},
	}
	doc := tour.toXML()
	raw, err := xml.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var parsed presetTourRespXML
	if err := xml.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	back := presetTourFromXML(parsed)
	if back.Token != "T1" || back.Name != "夜间巡航" || !back.AutoStart || back.Direction != "Forward" {
		t.Fatalf("tour mismatch: %+v", back)
	}
	if len(back.Spots) != 2 || back.Spots[0].PresetToken != "1" || back.Spots[0].StayTime != 15*time.Second {
		t.Fatalf("spot mismatch: %+v", back.Spots)
	}
	if back.Spots[0].Speed == nil || back.Spots[0].Speed.PanTilt == nil || back.Spots[0].Speed.PanTilt.X != 0.5 {
		t.Fatalf("speed mismatch: %+v", back.Spots[0].Speed)
	}
}

func TestPresetTourOperations(t *testing.T) {
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		var resp string
		switch {
		case strings.Contains(string(b), "GetPresetTours>"):
			resp = `<soap:Envelope xmlns:soap="http://www.w3.org/2003/05/soap-envelope"><soap:Body>
<tptz:GetPresetToursResponse xmlns:tptz="http://www.onvif.org/ver20/ptz/wsdl">
 <tptz:PresetTour token="T1"><tt:Name xmlns:tt="http://www.onvif.org/ver10/schema">A</tt:Name>
  <tt:Status xmlns:tt="http://www.onvif.org/ver10/schema"><tt:State>Idle</tt:State></tt:Status>
  <tt:AutoStart xmlns:tt="http://www.onvif.org/ver10/schema">false</tt:AutoStart>
  <tt:StartingCondition xmlns:tt="http://www.onvif.org/ver10/schema"><tt:Direction>Forward</tt:Direction></tt:StartingCondition>
  <tt:TourSpot xmlns:tt="http://www.onvif.org/ver10/schema"><tt:PresetDetail><tt:PresetToken>7</tt:PresetToken></tt:PresetDetail><tt:StayTime>PT20S</tt:StayTime></tt:TourSpot>
 </tptz:PresetTour>
</tptz:GetPresetToursResponse></soap:Body></soap:Envelope>`
		case strings.Contains(string(b), "CreatePresetTour>"):
			resp = `<soap:Envelope xmlns:soap="http://www.w3.org/2003/05/soap-envelope"><soap:Body>
<tptz:CreatePresetTourResponse xmlns:tptz="http://www.onvif.org/ver20/ptz/wsdl"><tptz:PresetTourToken>NEW1</tptz:PresetTourToken></tptz:CreatePresetTourResponse></soap:Body></soap:Envelope>`
		case strings.Contains(string(b), "ModifyPresetTour>"):
			resp = `<soap:Envelope xmlns:soap="http://www.w3.org/2003/05/soap-envelope"><soap:Body><tptz:ModifyPresetTourResponse xmlns:tptz="http://www.onvif.org/ver20/ptz/wsdl"/></soap:Body></soap:Envelope>`
		case strings.Contains(string(b), "OperatePresetTour>"):
			resp = `<soap:Envelope xmlns:soap="http://www.w3.org/2003/05/soap-envelope"><soap:Body><tptz:OperatePresetTourResponse xmlns:tptz="http://www.onvif.org/ver20/ptz/wsdl"/></soap:Body></soap:Envelope>`
		default:
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(resp))
	}))
	defer server.Close()

	c, err := NewClient("http://127.0.0.1/onvif/device_service")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	c.ptzEndpoint = server.URL
	ctx := context.Background()

	tours, err := c.GetPresetTours(ctx, "PROFILE1")
	if err != nil || len(tours) != 1 {
		t.Fatalf("GetPresetTours: %v %+v", err, tours)
	}
	if tours[0].Token != "T1" || tours[0].Name != "A" || len(tours[0].Spots) != 1 ||
		tours[0].Spots[0].PresetToken != "7" || tours[0].Spots[0].StayTime != 20*time.Second {
		t.Fatalf("unexpected tour: %+v", tours[0])
	}

	token, err := c.CreatePresetTour(ctx, "PROFILE1")
	if err != nil || token != "NEW1" {
		t.Fatalf("CreatePresetTour: %q %v", token, err)
	}
	if err := c.ModifyPresetTour(ctx, "PROFILE1", tours[0]); err != nil {
		t.Fatalf("ModifyPresetTour: %v", err)
	}
	if err := c.OperatePresetTour(ctx, "PROFILE1", "T1", "Start"); err != nil {
		t.Fatalf("OperatePresetTour: %v", err)
	}
	found := false
	for _, b := range bodies {
		if strings.Contains(b, "<tptz:TourSpot") || strings.Contains(b, "<tt:TourSpot") {
			found = true
		}
	}
	if !found {
		t.Fatalf("ModifyPresetTour body missing spots: %v", bodies)
	}
}

func TestGetStatusParsesUTCTime(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<soap:Envelope xmlns:soap="http://www.w3.org/2003/05/soap-envelope"><soap:Body>
<tptz:GetStatusResponse xmlns:tptz="http://www.onvif.org/ver20/ptz/wsdl">
 <tptz:PTZStatus xmlns:tt="http://www.onvif.org/ver10/schema">
  <tt:Position><tt:PanTilt x="12.5" y="-3" space="space1"/><tt:Zoom x="2.2" space="space2"/></tt:Position>
  <tt:MoveStatus><tt:PanTilt>IDLE</tt:PanTilt><tt:Zoom>MOVING</tt:Zoom></tt:MoveStatus>
  <tt:UtcTime>2024-01-02T10:00:00Z</tt:UtcTime>
 </tptz:PTZStatus>
</tptz:GetStatusResponse></soap:Body></soap:Envelope>`))
	}))
	defer server.Close()

	c, err := NewClient("http://127.0.0.1/onvif/device_service")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	c.ptzEndpoint = server.URL
	st, err := c.GetStatus(context.Background(), "P1")
	if err != nil {
		t.Fatalf("GetStatus: %v", err)
	}
	if st.Position == nil || st.Position.PanTilt == nil || st.Position.PanTilt.X != 12.5 ||
		st.Position.Zoom == nil || st.Position.Zoom.X != 2.2 {
		t.Fatalf("position: %+v", st.Position)
	}
	if st.MoveStatus == nil || st.MoveStatus.Zoom != "MOVING" {
		t.Fatalf("move status: %+v", st.MoveStatus)
	}
	if st.UTCTime.IsZero() {
		t.Fatal("UTCTime not parsed")
	}
}
