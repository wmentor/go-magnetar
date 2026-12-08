package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/invopop/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sashabaranov/go-openai"
)

const (
	StatusOK = "OK"
)

var ErrToolNotFound = errors.New("tool not found")

type Response struct {
	Status string            `json:"status"`
	Result string            `json:"result,omitempty"`
	Errors map[string]string `json:"errors,omitempty"`
}

type MaskService interface {
	Process(ctx context.Context, input string) string
}

// Validatable — интерфейс для ozzo-validation.
type Validatable interface {
	Validate() error
}

type ToolFunc func(ctx context.Context, rawJSON []byte) string

type Store struct {
	tools       map[string]Tool
	mcpTools    map[string]ToolMCP
	maskService MaskService
	mtx         sync.RWMutex
}

func NewStore(maskServ MaskService) *Store {
	return &Store{
		tools:       make(map[string]Tool),
		mcpTools:    make(map[string]ToolMCP),
		maskService: maskServ,
	}
}

func (s *Store) Register[T any](name, description string, execFunc func(ctx context.Context, request *T) (any, error), opts ...ToolOption) {
	s.mtx.Lock()
	defer s.mtx.Unlock()

	reflector := &jsonschema.Reflector{
		AllowAdditionalProperties: false,
		DoNotReference:            true,
	}

	schema := reflector.Reflect(new(T))
	schema.AdditionalProperties = nil

	toolDef := func() openai.Tool {
		return openai.Tool{
			Type: openai.ToolTypeFunction,
			Function: &openai.FunctionDefinition{
				Name:        name,
				Description: description,
				Parameters:  schema,
				Strict:      true,
			},
		}
	}

	handler := func(ctx context.Context, rawJSON []byte) string {
		var args T

		dec := json.NewDecoder(bytes.NewReader(rawJSON))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&args); err != nil {
			return formatLLMError(translateJSONError(err))
		}

		if validatable, ok := any(&args).(Validatable); ok {
			if err := validatable.Validate(); err != nil {
				if valErr, ok := errors.AsType[validation.Errors](err); ok {
					errMap := make(map[string]string)
					for k, v := range valErr {
						errMap[k] = v.Error()
					}
					return formatLLMError(errMap)
				}
			}
		}

		bizResult, err := execFunc(ctx, &args)
		if err != nil {
			return formatLLMError(map[string]string{"internal_error": err.Error()})
		}

		if res, ok := bizResult.(*Response); ok {
			res.Result = s.maskService.Process(ctx, res.Result)
			bizResult = res
		}

		successJSON, marshalErr := json.Marshal(bizResult)
		if marshalErr != nil {
			return formatLLMError(map[string]string{"internal_error": "failed to marshal response object"})
		}

		return string(successJSON)
	}

	t := Tool{
		Name:       name,
		Definition: toolDef,
		Execute:    handler,
	}

	for _, opt := range opts {
		opt(&t)
	}

	s.tools[name] = t
}

func (s *Store) RegisterOurToolMCP[T any](name, description string, execFunc func(ctx context.Context, request *T) (any, error)) {
	s.mtx.Lock()
	defer s.mtx.Unlock()

	reflector := &jsonschema.Reflector{
		AllowAdditionalProperties: false,
		DoNotReference:            true,
	}

	schema := reflector.Reflect(new(T))
	schema.AdditionalProperties = nil

	inputDefinition, _ := schema.MarshalJSON()

	handler := func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args T

		if errRes, err := mcpOurParseArgs(req, &args); err != nil || errRes != nil {
			return errRes, err
		}

		if validatable, ok := any(&args).(Validatable); ok {
			if err := validatable.Validate(); err != nil {
				return mcpOurToolErr(err)
			}
		}

		bizResult, err := execFunc(ctx, &args)
		if err != nil {
			return mcpOurToolErr(err)
		}

		if res, ok := bizResult.(*Response); ok {
			res.Result = s.maskService.Process(ctx, res.Result)
			bizResult = res
		}

		if res, ok := bizResult.(*Response); ok {
			return mcpOurResultText(s.maskService.Process(context.Background(), res.Result))
		}

		successJSON, marshalErr := json.Marshal(bizResult)
		if marshalErr != nil {
			return mcpOurToolErr(marshalErr)
		}

		return mcpOurResultText(s.maskService.Process(context.Background(), string(successJSON)))
	}

	t := ToolMCP{
		Name:        name,
		Description: description,
		InputSchema: inputDefinition,
		Exec:        handler,
	}

	s.mcpTools[name] = t
}

// RegisterWithSchema registers a tool with a pre-built JSON schema (e.g., from an external MCP server).
// The execFunc receives raw JSON arguments and must return a result or error.
// Unlike Register, this method does NOT register the tool in mcpTools — it is only
// available for LLM tool calls.
func (s *Store) RegisterWithSchema(
	name, description string,
	inputSchema json.RawMessage,
	execFunc func(ctx context.Context, rawArgs json.RawMessage) (any, error),
	opts ...ToolOption,
) {
	s.mtx.Lock()
	defer s.mtx.Unlock()

	// Use the provided schema directly as the OpenAI function parameters.
	// json.RawMessage implements the any interface and serializes as-is.
	toolDef := func() openai.Tool {
		return openai.Tool{
			Type: openai.ToolTypeFunction,
			Function: &openai.FunctionDefinition{
				Name:        name,
				Description: description,
				Parameters:  inputSchema,
			},
		}
	}

	handler := func(ctx context.Context, rawJSON []byte) string {
		// Pass the raw JSON arguments directly to the execFunc.
		bizResult, err := execFunc(ctx, json.RawMessage(rawJSON))
		if err != nil {
			return formatLLMError(map[string]string{"internal_error": err.Error()})
		}

		if res, ok := bizResult.(*Response); ok {
			res.Result = s.maskService.Process(ctx, res.Result)
			bizResult = res
		}

		successJSON, marshalErr := json.Marshal(bizResult)
		if marshalErr != nil {
			return formatLLMError(map[string]string{"internal_error": "failed to marshal response object"})
		}

		return string(successJSON)
	}

	t := Tool{
		Name:       name,
		Definition: toolDef,
		Execute:    handler,
	}

	for _, opt := range opts {
		opt(&t)
	}

	s.tools[name] = t
}

func (s *Store) GetTool(name string) (Tool, error) {
	s.mtx.RLock()
	defer s.mtx.RUnlock()
	if t, ok := s.tools[name]; ok {
		return t, nil
	}
	return Tool{}, ErrToolNotFound
}

func (s *Store) Tools() []Tool {
	s.mtx.RLock()
	defer s.mtx.RUnlock()
	result := make([]Tool, 0, len(s.tools))
	for _, t := range s.tools {
		result = append(result, t)
	}
	return result
}

// CloneWith returns a copy of the store containing only the specified tools.
// Returns an error if any of the requested tools are not found.
func (s *Store) CloneWith(toolNames ...string) (*Store, error) {
	s.mtx.RLock()
	defer s.mtx.RUnlock()

	if slices.Contains(toolNames, "*") {
		cloned := NewStore(s.maskService)
		cloned.tools = maps.Clone(s.tools)
		return cloned, nil
	}

	cloned := NewStore(s.maskService)

	missing := make([]string, 0)

	for _, name := range toolNames {
		tool, ok := s.tools[name]
		if !ok {
			missing = append(missing, name)
			continue
		}
		cloned.tools[name] = tool
	}

	if len(missing) > 0 {
		return nil, fmt.Errorf("tools not found: %s", strings.Join(missing, ", "))
	}

	return cloned, nil
}

func (s *Store) OutToolsMCP() []ToolMCP {
	values := slices.Collect(maps.Values(s.mcpTools))
	sort.SliceStable(values, func(i, j int) bool {
		return values[i].Name < values[j].Name
	})
	return values
}

func translateJSONError(err error) map[string]string {
	errMap := make(map[string]string)
	errStr := err.Error()

	if strings.Contains(errStr, "unknown field") {
		errMap["structure_error"] = "You provided an unsupported parameter. Please check the tool schema and try again."
	} else if strings.Contains(errStr, "cannot unmarshal") {
		errMap["type_error"] = "Data type mismatch (e.g., passed a string instead of an integer)."
	} else {
		errMap["json_error"] = "Invalid JSON syntax."
	}
	return errMap
}

func formatLLMError(errs map[string]string) string {
	res, _ := json.Marshal(map[string]any{ //nolint:errchkjson // ok.
		"status": "validation_failed",
		"errors": errs,
	})
	return string(res)
}
