package types

import (
	"reflect"
	"testing"
)

func TestMentionNormalize(t *testing.T) {
	mention := Mention{
		AtUserIDs: []string{" user1 ", "user1", "", "user2"},
		AtMobiles: []string{" 13800000000 ", "13800000000", "13900000000"},
		AtAll:     true,
	}
	got := mention.Normalize()
	if !reflect.DeepEqual(got.AtUserIDs, []string{"user1", "user2"}) || !reflect.DeepEqual(got.AtMobiles, []string{"13800000000", "13900000000"}) || !got.AtAll {
		t.Fatalf("unexpected normalized mention: %+v", got)
	}
	if !mention.Empty() == false || (Mention{}).Empty() == false {
		t.Fatalf("unexpected Empty results")
	}
	many := make([]string, 0, 25)
	for index := 0; index < 25; index++ {
		many = append(many, string(rune('a'+index%26))+string(rune('0'+index/10)))
	}
	if limited := (Mention{AtUserIDs: many}).Normalize().AtUserIDs; len(limited) != 20 {
		t.Fatalf("mention values should be capped at 20, got %d", len(limited))
	}
}

func TestMentionValidate(t *testing.T) {
	valid := Mention{
		AtUserIDs: []string{"ou_123", "user.name@example.com"},
		AtMobiles: []string{"+86-13800000000"},
		AtAll:     true,
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid mention rejected: %v", err)
	}
	tooMany := make([]string, 21)
	for index := range tooMany {
		tooMany[index] = "user" + string(rune('a'+index%26))
	}
	for _, invalid := range []Mention{
		{AtUserIDs: []string{"bad id"}},
		{AtUserIDs: []string{""}},
		{AtMobiles: []string{"not-a-phone"}},
		{AtMobiles: []string{"12"}},
		{AtUserIDs: tooMany},
		{AtMobiles: make([]string, 21)},
	} {
		if err := invalid.Validate(); err == nil {
			t.Fatalf("invalid mention accepted: %+v", invalid)
		}
	}
}
