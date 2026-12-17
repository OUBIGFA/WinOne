//go:build windows

package main

import (
	"encoding/json"
	"testing"
	"winone/internal/host"
)

type collectedActionFixture struct {
	response host.Response
	request  host.Request
}

func (m *collectedActionFixture) Status() host.Module { return host.Module{State: "ready"} }
func (m *collectedActionFixture) Enabled() bool       { return true }
func (m *collectedActionFixture) Handle(r host.Request) host.Response {
	m.request = r
	return m.response
}

func TestCollectedActionRequiresDeliveryConfirmation(t *testing.T) {
	for _, body := range []string{`{}`, `null`, `{"delivered":false}`} {
		worker := &collectedActionFixture{response: host.Response{Result: json.RawMessage(body)}}
		if err := performCollectedAction(worker, "item", true, collectedAction{ID: "open"}); err == nil {
			t.Errorf("unconfirmed action accepted: %s", body)
		}
	}
	worker := &collectedActionFixture{response: host.Response{Result: json.RawMessage(`{"delivered":true}`)}}
	if err := performCollectedAction(worker, "item", true, collectedAction{ID: "hide"}); err != nil {
		t.Fatal(err)
	}
	var params struct {
		ID, Action string
		Right      bool
	}
	if err := json.Unmarshal(worker.request.Params, &params); err != nil {
		t.Fatal(err)
	}
	if params.ID != "item" || params.Action != "hide" || params.Right {
		t.Fatal(params)
	}
}

func TestHostedMenuActionsRemainOwnedByWinOne(t *testing.T) {
	for _, locale := range []string{"zh-CN", "en-US"} {
		hosted := collectedActions(true, locale)
		if len(hosted) != 4 {
			t.Fatal(hosted)
		}
		for i, id := range []string{"open", "hide", "release", "quit"} {
			if hosted[i].ID != id || hosted[i].Right || hosted[i].Title == "" {
				t.Fatal(hosted)
			}
		}
		native := collectedActions(false, locale)
		if len(native) != 2 || native[0].ID != "open" || native[1].ID != "menu" || !native[1].Right {
			t.Fatal(native)
		}
	}
}

func TestCollectedDoubleClickReachesWorker(t *testing.T) {
	worker := &collectedActionFixture{response: host.Response{Result: json.RawMessage(`{"delivered":true}`)}}
	if err := performCollectedAction(worker, "native-icon", false, collectedAction{ID: "double"}); err != nil {
		t.Fatal(err)
	}
	var params struct {
		Action string
		Right  bool
	}
	if err := json.Unmarshal(worker.request.Params, &params); err != nil {
		t.Fatal(err)
	}
	if params.Action != "double" || params.Right {
		t.Fatal("Double-click was reduced to a single click", params)
	}
}

func TestCollectedGesturePreservesSingleHostedAndRightActions(t *testing.T) {
	for _, tc := range []struct {
		id            string
		hosted, shift bool
		want          string
	}{
		{"open", false, false, "open"}, {"open", false, true, "open"},
		{"open", true, true, "open"}, {"menu", false, true, "menu"},
	} {
		if got := collectedGesture(collectedAction{ID: tc.id}, tc.hosted, tc.shift); got.ID != tc.want {
			t.Fatal(tc, got)
		}
	}
}

func TestPollCollectedIconsIncrementalRevisionAndArrayCompatibility(t *testing.T) {
	worker := &collectedActionFixture{
		response: host.Response{Result: json.RawMessage(`{"revision":7,"icons":[{"id":"a","name":"FreeDrive","hosted":false}]}`)},
	}
	icons, rev, unchanged, ok := pollCollectedIcons(worker, 0)
	if !ok || unchanged || rev != 7 || len(icons) != 1 || icons[0].Name != "FreeDrive" {
		t.Fatalf("initial poll = icons:%+v rev:%d unchanged:%t ok:%t", icons, rev, unchanged, ok)
	}

	worker.response = host.Response{Result: json.RawMessage(`{"revision":7,"unchanged":true}`)}
	icons, rev, unchanged, ok = pollCollectedIcons(worker, 7)
	if !ok || !unchanged || rev != 7 || len(icons) != 0 {
		t.Fatalf("unchanged poll = icons:%+v rev:%d unchanged:%t ok:%t", icons, rev, unchanged, ok)
	}
	var sent struct {
		Since        uint64 `json:"since"`
		WithRevision bool   `json:"withRevision"`
	}
	if err := json.Unmarshal(worker.request.Params, &sent); err != nil || sent.Since != 7 || !sent.WithRevision {
		t.Fatalf("unexpected poll params: %s (%v)", string(worker.request.Params), err)
	}

	// Plain array responses remain supported for compatibility fixtures.
	worker.response = host.Response{Result: json.RawMessage(`[{"id":"b","name":"Legacy","hosted":true}]`)}
	icons, rev, unchanged, ok = pollCollectedIcons(worker, 7)
	if !ok || unchanged || rev != 0 || len(icons) != 1 || !icons[0].Hosted {
		t.Fatalf("array fallback = icons:%+v rev:%d unchanged:%t ok:%t", icons, rev, unchanged, ok)
	}
}
