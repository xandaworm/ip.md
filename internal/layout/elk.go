package layout

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/dop251/goja"
)

// elkSource is elkjs (https://github.com/kieler/elkjs), unmodified.
// License: EPL-2.0, see elkjs/LICENSE.md.
//
//go:embed elkjs/elk.bundled.js
var elkSource string

// The driver runs one layout and stores the result on a plain object,
// because elkjs answers through a Promise.
const elkDriver = `
var __elk = new ELK();
function __layout(input) {
	var out = { done: false, result: "", error: "" };
	__elk.layout(JSON.parse(input)).then(
		function (r) { out.result = JSON.stringify(r); out.done = true; },
		function (e) { out.error = String((e && e.message) || e); out.done = true; }
	);
	return out;
}
`

// elkEngine is one JavaScript runtime with elkjs loaded. goja runtimes are
// not safe for concurrent use, so calls are serialized with mu.
type elkEngine struct {
	mu     sync.Mutex
	vm     *goja.Runtime
	layout goja.Callable
	timers []goja.Callable
}

var (
	engineOnce sync.Once
	engine     *elkEngine
	engineErr  error
)

func getEngine() (*elkEngine, error) {
	engineOnce.Do(func() { engine, engineErr = newEngine() })
	return engine, engineErr
}

func newEngine() (*elkEngine, error) {
	e := &elkEngine{vm: goja.New()}
	g := e.vm.GlobalObject()
	// elkjs looks for a global object and uses setTimeout to pass messages
	// between its API and its in-process "worker".
	if err := g.Set("global", g); err != nil {
		return nil, err
	}
	err := g.Set("setTimeout", func(call goja.FunctionCall) goja.Value {
		if fn, ok := goja.AssertFunction(call.Argument(0)); ok {
			e.timers = append(e.timers, fn)
		}
		return goja.Undefined()
	})
	if err != nil {
		return nil, err
	}
	// elkjs only logs through console; drop it.
	if _, err := e.vm.RunString(`var console = { log: function () {}, warn: function () {}, error: function () {}, err: function () {} };`); err != nil {
		return nil, err
	}
	if _, err := e.vm.RunScript("elk.bundled.js", elkSource); err != nil {
		return nil, fmt.Errorf("loading elkjs: %w", err)
	}
	if _, err := e.vm.RunScript("driver.js", elkDriver); err != nil {
		return nil, fmt.Errorf("starting elkjs: %w", err)
	}
	fn, ok := goja.AssertFunction(g.Get("__layout"))
	if !ok {
		return nil, errors.New("elkjs driver has no __layout function")
	}
	e.layout = fn
	// new ELK() queued a "register algorithms" message; deliver it now.
	if err := e.drain(func() bool { return false }); err != nil {
		return nil, err
	}
	return e, nil
}

// drain runs queued timers until done reports true or none are left.
func (e *elkEngine) drain(done func() bool) error {
	for !done() && len(e.timers) > 0 {
		fn := e.timers[0]
		e.timers = e.timers[1:]
		if _, err := fn(goja.Undefined()); err != nil {
			return fmt.Errorf("elk: %w", err)
		}
	}
	return nil
}

// run lays out an ELK JSON graph and decodes the result into out.
func (e *elkEngine) run(in any, out any) error {
	input, err := json.Marshal(in)
	if err != nil {
		return err
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	v, err := e.layout(goja.Undefined(), e.vm.ToValue(string(input)))
	if err != nil {
		return fmt.Errorf("elk: %w", err)
	}
	res := v.ToObject(e.vm)

	// Promise jobs run after each call into the VM; timers we run here.
	done := func() bool { return res.Get("done").ToBoolean() }
	if err := e.drain(done); err != nil {
		return err
	}
	if !done() {
		return errors.New("elk: layout never finished")
	}
	if msg := res.Get("error").String(); msg != "" {
		return fmt.Errorf("elk: %s", msg)
	}
	return json.Unmarshal([]byte(res.Get("result").String()), out)
}
