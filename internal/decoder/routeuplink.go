package decoder

import (
	"fmt"
	"regexp"
	"strings"
)

// RouteUplink is a route sent to the aircraft's flight computer: the fixes it is to fly, as `POS/RF` followed by the names, dot-separated.
type RouteUplink struct {
	Route []string `json:"route"`
}

// The same head as a request for winds (a message number and sublabel header, either of which may be there), and the same blocks and checksum.
var routeUplinkHead = regexp.MustCompile(`^(?:[A-Z0-9]{10})?(?:-#M[A-Z0-9]{1,2}|#M[A-Z0-9]{1,2})?POS/RF(.+)$`)

// ParseRouteUplink reads a route uplink, or reports that the text is not one. A long route comes in blocks that each begin with the header again
// (`-#MD`), which can fall inside a fix's name (`BJETN.J` and `-#MDEEPR` are BJETN.JEEPR), so the blocks are joined before the names are split.
func ParseRouteUplink(text string) (RouteUplink, bool) {
	t := strings.Join(strings.Fields(text), "")
	m := routeUplinkHead.FindStringSubmatch(t)
	if m == nil {
		return RouteUplink{}, false
	}
	body := pwiCRC.ReplaceAllString(pwiBlock.ReplaceAllString(m[1], ""), "")
	var r RouteUplink
	for _, f := range strings.Split(body, ".") {
		if f != "" {
			r.Route = append(r.Route, f)
		}
	}
	return r, len(r.Route) >= 2
}

func decodeRouteUplink(m Message) (Result, bool) {
	p, ok := ParseRouteUplink(m.Text)
	if !ok {
		return Result{}, false
	}
	r := Result{Kind: KindRoute, Label: m.Label, Dir: Uplink, Body: strings.TrimSpace(m.Text), Fields: map[string]any{"route": p}}
	if r.Label == "" {
		r.Label = "H1"
	}
	n := len(p.Route)
	r.Summary = fmt.Sprintf("Route sent to the aircraft: %d points %s → %s", n, p.Route[0], p.Route[n-1])
	r.Text = r.Summary + "\nRoute: " + strings.Join(p.Route, " ")
	return r, true
}
