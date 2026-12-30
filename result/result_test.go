package result

import (
	"strings"
	"testing"
)

func TestSendResultsStatisticalResult(t *testing.T) {
	ok := SendResults{{ChannelType: "lark", Success: true}, {ChannelType: "wecom", Success: true}}
	success, failed, err := ok.StatisticalResult()
	if success != 2 || failed != 0 || err != nil {
		t.Fatalf("all success should not return error: success=%d failed=%d err=%v", success, failed, err)
	}
	message := "rejected"
	partial := SendResults{{ChannelType: "lark", Success: true}, {ChannelType: "wecom", Success: false, Error: &message}}
	success, failed, err = partial.StatisticalResult()
	if success != 1 || failed != 1 || err == nil || !strings.Contains(err.Error(), "wecom: rejected") {
		t.Fatalf("unexpected partial result: success=%d failed=%d err=%v", success, failed, err)
	}
	var nilResults *SendResults
	if success, failed, err := nilResults.StatisticalResult(); success != 0 || failed != 0 || err != nil {
		t.Fatalf("nil results should be safe: %d %d %v", success, failed, err)
	}
}
