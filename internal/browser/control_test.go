package browser

import (
	"math"
	"strings"
	"testing"
)

func TestCommandsRejectUnboundedOrUnsupportedInput(t *testing.T) {
	for _, command := range []Command{
		{Type: "evaluate", Text: "arbitrary javascript"}, {Type: "navigate"}, {Type: "text", Text: strings.Repeat("x", 2049)},
		{Type: "mousemove", X: math.NaN()}, {Type: "scroll", DeltaY: math.Inf(1)}, {Type: "mousedown", X: Width},
		{Type: "mousedown", Button: "invalid"}, {Type: "keydown", Key: "a", Modifiers: 16},
	} {
		if command.Validate() == nil {
			t.Fatalf("invalid command accepted: %+v", command)
		}
	}
	for _, command := range []Command{{Type: "mousemove", X: 20, Y: 30}, {Type: "keydown", Key: "a", Code: "KeyA"}, {Type: "text", Text: "Hello 世界"}, {Type: "back"}} {
		if err := command.Validate(); err != nil {
			t.Fatal(err)
		}
	}
}
