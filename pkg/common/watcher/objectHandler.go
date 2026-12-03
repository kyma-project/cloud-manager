package watcher

import (
	"context"
	"encoding/json"
	"os"
	"sync"
	"time"

	jsonpatch "github.com/evanphx/json-patch/v5"
	"github.com/patrickmn/go-cache"
	"gopkg.in/yaml.v3"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

type ObjectHandler interface {
	OnObject(ctx context.Context, gvk schema.GroupVersionKind, request reconcile.Request, obj client.Object) error
}

// LogWriter owns serialization, mutex, and the "---\n" separator for a write target.
type LogWriter interface {
	Write(data map[string]any) error
}

// FileLogWriter appends YAML documents to a file.
type FileLogWriter struct {
	filePath string
	mu       sync.Mutex
}

func NewFileLogWriter(filePath string) *FileLogWriter {
	return &FileLogWriter{filePath: filePath}
}

func (w *FileLogWriter) Write(data map[string]any) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	f, err := os.OpenFile(w.filePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	if _, err = f.WriteString("---\n"); err != nil {
		return err
	}

	enc := yaml.NewEncoder(f)
	enc.SetIndent(2)
	if err = enc.Encode(data); err != nil {
		return err
	}
	return enc.Close()
}

// StdoutLogWriter writes YAML documents to stdout.
type StdoutLogWriter struct {
	mu sync.Mutex
}

func NewStdoutLogWriter() *StdoutLogWriter {
	return &StdoutLogWriter{}
}

func (w *StdoutLogWriter) Write(data map[string]any) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if _, err := os.Stdout.WriteString("---\n"); err != nil {
		return err
	}

	enc := yaml.NewEncoder(os.Stdout)
	enc.SetIndent(2)
	if err := enc.Encode(data); err != nil {
		return err
	}
	return enc.Close()
}

// YamlLoggingObjectHandler shapes the data map and delegates writing to a LogWriter.
type YamlLoggingObjectHandler struct {
	writer LogWriter
}

func NewYamlLoggingObjectHandler(writer LogWriter) *YamlLoggingObjectHandler {
	return &YamlLoggingObjectHandler{writer: writer}
}

func (h *YamlLoggingObjectHandler) OnObject(_ context.Context, gvk schema.GroupVersionKind, request reconcile.Request, obj client.Object) error {
	data := map[string]any{
		"timestamp": time.Now().Format(time.RFC3339Nano),
	}
	if request.Name != "" || request.Namespace != "" {
		data["request"] = request.String()
	}
	if gvk.GroupVersion().String() != "" || gvk.Kind != "" {
		gvkmap := map[string]any{}
		if gvk.GroupVersion().String() != "" {
			gvkmap["apiVersion"] = gvk.GroupVersion().String()
		}
		if gvk.Kind != "" {
			gvkmap["kind"] = gvk.Kind
		}
		data["gvk"] = gvkmap
	}
	if obj != nil {
		u, err := toUnstructured(obj)
		if err != nil {
			return err
		}
		redacted, err := redactObject(u)
		if err != nil {
			return err
		}
		data["object"] = redacted.(*unstructured.Unstructured).Object
	}
	return h.writer.Write(data)
}

// DiffObjectHandler forwards only changed fields to its inner handler.
type DiffObjectHandler struct {
	inner ObjectHandler
	state *cache.Cache
}

func NewDiffObjectHandler(inner ObjectHandler) ObjectHandler {
	return &DiffObjectHandler{inner: inner, state: cache.New(30*time.Minute, 5*time.Minute)}
}

func (d *DiffObjectHandler) OnObject(ctx context.Context, gvk schema.GroupVersionKind, request reconcile.Request, obj client.Object) error {
	if obj == nil {
		err := d.inner.OnObject(ctx, gvk, request, nil)
		d.state.Delete(request.String())
		return err
	}
	if request.Name == "" || obj.GetName() == "" {
		return d.inner.OnObject(ctx, gvk, request, obj)
	}
	objGVK := obj.GetObjectKind().GroupVersionKind()
	if objGVK.Group == "" && objGVK.Version == "" {
		return d.inner.OnObject(ctx, gvk, request, obj)
	}

	stripped, err := redactObject(obj)
	if err != nil {
		return err
	}

	key := request.String()
	prior, exists := d.state.Get(key)
	if !exists {
		d.state.Set(key, stripped, cache.DefaultExpiration)
		return d.inner.OnObject(ctx, gvk, request, stripped)
	}

	priorObj := prior.(client.Object)
	priorU, err := toUnstructured(priorObj)
	if err != nil {
		return err
	}
	currentU, err := toUnstructured(stripped)
	if err != nil {
		return err
	}

	priorJSON, err := json.Marshal(priorU.Object)
	if err != nil {
		return err
	}
	currentJSON, err := json.Marshal(currentU.Object)
	if err != nil {
		return err
	}

	patchBytes, err := jsonpatch.CreateMergePatch(priorJSON, currentJSON)
	if err != nil {
		return err
	}

	var patchMap map[string]any
	if err = json.Unmarshal(patchBytes, &patchMap); err != nil {
		return err
	}
	patchObj := &unstructured.Unstructured{Object: patchMap}
	patchObj.SetAPIVersion(gvk.GroupVersion().String())
	patchObj.SetKind(gvk.Kind)
	patchObj.SetName(obj.GetName())
	patchObj.SetNamespace(obj.GetNamespace())

	d.state.Set(key, stripped, cache.DefaultExpiration)
	return d.inner.OnObject(ctx, gvk, request, patchObj)
}

// toUnstructured returns obj as *unstructured.Unstructured, JSON-round-tripping if necessary.
func toUnstructured(obj client.Object) (*unstructured.Unstructured, error) {
	if u, ok := obj.(*unstructured.Unstructured); ok {
		return u, nil
	}
	raw, err := json.Marshal(obj)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err = json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return &unstructured.Unstructured{Object: m}, nil
}

// redactObject strips managedFields and redacts Secret data/stringData values.
func redactObject(obj client.Object) (client.Object, error) {
	u, err := toUnstructured(obj)
	if err != nil {
		return nil, err
	}
	// deep-copy via JSON round-trip so we don't mutate the caller's object
	raw, err := json.Marshal(u.Object)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err = json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	if meta, ok := m["metadata"].(map[string]any); ok {
		delete(meta, "managedFields")
	}
	if u.GetKind() == "Secret" && (u.GetAPIVersion() == "v1" || u.GetAPIVersion() == "") {
		for _, field := range []string{"data", "stringData"} {
			if d, ok := m[field].(map[string]any); ok {
				for k := range d {
					d[k] = "*****"
				}
			}
		}
	}
	return &unstructured.Unstructured{Object: m}, nil
}

func NewDefaultObjectHandler(filePath string) ObjectHandler {
	return &DiffObjectHandler{
		inner: &YamlLoggingObjectHandler{writer: NewFileLogWriter(filePath)},
		state: cache.New(30*time.Minute, 5*time.Minute),
	}
}
