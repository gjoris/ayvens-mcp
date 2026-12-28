package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/cucumber/godog"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestFeatures runs the Gherkin scenarios in features/ against the real MCP
// server (run + newServer) over an in-memory transport, with the fake Ayvens
// site from service_test.go instead of the network.
func TestFeatures(t *testing.T) {
	suite := godog.TestSuite{
		Name: "ayvens-mcp",
		ScenarioInitializer: func(sc *godog.ScenarioContext) {
			w := &world{t: t}
			w.register(sc)
		},
		Options: &godog.Options{Format: "pretty", Paths: []string{"features"}, Strict: true, TestingT: t},
	}
	if suite.Run() != 0 {
		t.Fatal("feature scenarios failed")
	}
}

type world struct {
	t       *testing.T
	fake    *fakeAyvens
	session *mcp.ClientSession
	done    chan error
	cancel  context.CancelFunc

	result *mcp.CallToolResult
	data   map[string]any
	tools  []string
}

func (w *world) register(sc *godog.ScenarioContext) {
	sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
		return ctx, w.start()
	})
	sc.After(func(ctx context.Context, _ *godog.Scenario, err error) (context.Context, error) {
		return ctx, w.stop()
	})
	sc.Step(`^the Ayvens site has the fixture stock$`, func() error { return nil })
	sc.Step(`^the site answers the stock with HTTP (\d+)$`, func(code int) error { w.fake.gridStatus = code; return nil })
	sc.Step(`^the site answers the stock per location with HTTP (\d+)$`, func(code int) error { w.fake.locStatus = code; return nil })
	sc.Step(`^the site answers detail pages with HTTP (\d+)$`, func(code int) error { w.fake.detailStatus = code; return nil })
	sc.Step(`^the site no longer marks the link of a tile$`, func() error {
		w.fake.transform = func(p string) string { return strings.Replace(p, `class="link stretched-link"`, `class="title"`, 1) }
		return nil
	})
	sc.Step(`^the site lists no cars$`, func() error { w.fake.tiles = nil; return nil })

	sc.Step(`^I list the tools$`, w.listTools)
	sc.Step(`^I call "([^"]*)" with:$`, w.call)
	sc.Step(`^the tools are "([^"]*)"$`, w.toolsAre)
	sc.Step(`^the server reports name "([^"]*)" and version "([^"]*)"$`, w.serverInfo)
	sc.Step(`^the call succeeds$`, w.succeeds)
	sc.Step(`^the call fails with "([^"]*)"$`, w.failsWith)
	sc.Step(`^the result has (\d+) cars$`, w.carCount)
	sc.Step(`^the total number of matches is (\d+)$`, w.totalMatches)
	sc.Step(`^the cars are "([^"]*)"$`, w.carsAre)
	sc.Step(`^car "([^"]*)" has "([^"]*)" "([^"]*)"$`, w.carHas)
	sc.Step(`^the status count of "([^"]*)" is (\d+)$`, w.statusCount)
	sc.Step(`^the field "([^"]*)" is "([^"]*)"$`, w.fieldIs)
	sc.Step(`^the field "([^"]*)" contains "([^"]*)"$`, w.fieldContains)
	sc.Step(`^the site received (\d+) requests? for the full stock$`, w.fullStockRequests)
	sc.Step(`^the site received (\d+) requests? for "([^"]*)"$`, w.requestsFor)
}

// start runs the real server through run() on an in-memory transport and
// connects an MCP client to it.
func (w *world) start() error {
	w.fake, _ = newFakeAyvens(w.t)
	serviceFor = func(ttl time.Duration) *Service { return w.fake.service(ttl) }
	serverT, clientT := mcp.NewInMemoryTransports()
	ctx, cancel := context.WithCancel(context.Background())
	w.cancel, w.done = cancel, make(chan error, 1)
	go func() { w.done <- run(ctx, func(string) string { return "" }, serverT) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "bdd", Version: "1"}, nil)
	session, err := client.Connect(ctx, clientT, nil)
	w.session = session
	return err
}

func (w *world) stop() error {
	defer func() { serviceFor = NewService }()
	closeErr := w.session.Close()
	err := <-w.done // run returns once the client has disconnected
	w.cancel()
	return errors.Join(closeErr, err)
}

func (w *world) listTools(ctx context.Context) error {
	res, err := w.session.ListTools(ctx, nil)
	if err != nil {
		return err
	}
	for _, t := range res.Tools {
		w.tools = append(w.tools, t.Name)
	}
	sort.Strings(w.tools)
	return nil
}

func (w *world) toolsAre(want string) error {
	if got := strings.Join(w.tools, ", "); got != want {
		return fmt.Errorf("tools %q, want %q", got, want)
	}
	return nil
}

func (w *world) serverInfo(name, ver string) error {
	info := w.session.InitializeResult().ServerInfo
	if info.Name != name || info.Version != ver {
		return fmt.Errorf("server %s %s, want %s %s", info.Name, info.Version, name, ver)
	}
	return nil
}

func (w *world) call(ctx context.Context, tool string, args *godog.DocString) error {
	var in map[string]any
	if err := json.Unmarshal([]byte(args.Content), &in); err != nil {
		return fmt.Errorf("arguments are not JSON: %w", err)
	}
	res, err := w.session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: in})
	if err != nil {
		return err
	}
	w.result, w.data = res, nil
	if res.StructuredContent != nil {
		b, err := json.Marshal(res.StructuredContent)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(b, &w.data); err != nil {
			return err
		}
	}
	return nil
}

func (w *world) errorText() string {
	var parts []string
	for _, c := range w.result.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			parts = append(parts, t.Text)
		}
	}
	return strings.Join(parts, " ")
}

func (w *world) succeeds() error {
	if w.result.IsError {
		return fmt.Errorf("call failed: %s", w.errorText())
	}
	return nil
}

func (w *world) failsWith(want string) error {
	if !w.result.IsError {
		return errors.New("call succeeded, want an error")
	}
	if got := w.errorText(); !strings.Contains(got, want) {
		return fmt.Errorf("error %q does not contain %q", got, want)
	}
	return nil
}

func (w *world) cars() []map[string]any {
	var out []map[string]any
	list, _ := w.data["cars"].([]any)
	for _, c := range list {
		if m, ok := c.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func (w *world) carCount(n int) error {
	if got := len(w.cars()); got != n {
		return fmt.Errorf("%d cars, want %d", got, n)
	}
	return nil
}

func (w *world) totalMatches(n int) error {
	if got := w.data["total_matches"]; got != float64(n) {
		return fmt.Errorf("total_matches %v, want %d", got, n)
	}
	return nil
}

func (w *world) carsAre(want string) error {
	var ids []string
	for _, c := range w.cars() {
		ids = append(ids, fmt.Sprint(c["id"]))
	}
	if got := strings.Join(ids, ", "); got != want {
		return fmt.Errorf("cars %q, want %q", got, want)
	}
	return nil
}

// show renders a JSON value the way the feature files write it.
func show(v any, ok bool) string {
	switch {
	case !ok:
		return ""
	case v == nil:
		return "null"
	default:
		return fmt.Sprint(v)
	}
}

func (w *world) carHas(id, field, want string) error {
	for _, c := range w.cars() {
		if c["id"] == id {
			v, ok := c[field]
			if got := show(v, ok); got != want {
				return fmt.Errorf("car %s: %s = %q, want %q", id, field, got, want)
			}
			return nil
		}
	}
	return fmt.Errorf("car %s not in the result", id)
}

func (w *world) statusCount(status string, n int) error {
	counts, _ := w.data["status_count"].(map[string]any)
	if got := counts[status]; got != float64(n) {
		return fmt.Errorf("status_count[%q] = %v, want %d", status, got, n)
	}
	return nil
}

func (w *world) fieldIs(field, want string) error {
	v, ok := w.data[field]
	if got := show(v, ok); got != want {
		return fmt.Errorf("%s = %q, want %q", field, got, want)
	}
	return nil
}

func (w *world) fieldContains(field, want string) error {
	v, ok := w.data[field]
	if got := show(v, ok); !strings.Contains(got, want) {
		return fmt.Errorf("%s = %q does not contain %q", field, got, want)
	}
	return nil
}

func (w *world) fullStockRequests(n int) error {
	got := 0
	for _, r := range w.fake.requests {
		if strings.Contains(r, "Search-UpdateGrid") && !strings.Contains(r, "prefn1=") && strings.Contains(r, "start=0") {
			got++
		}
	}
	if got != n {
		return fmt.Errorf("%d requests for the full stock, want %d", got, n)
	}
	return nil
}

func (w *world) requestsFor(n int, prefix string) error {
	got := 0
	for _, r := range w.fake.requests {
		if strings.HasPrefix(r, prefix) {
			got++
		}
	}
	if got != n {
		return fmt.Errorf("%d requests for %q, want %d", got, prefix, n)
	}
	return nil
}
