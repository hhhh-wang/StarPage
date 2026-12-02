package httpserver

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"strings"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

type envelope struct {
	Code      any    `json:"code"`
	Data      any    `json:"data"`
	Message   string `json:"message"`
	RequestID string `json:"requestId"`
}

func requestID(r *http.Request) string {
	if id := middleware.GetReqID(r.Context()); id != "" {
		return id
	}
	return "unavailable"
}

func writeSuccess(w http.ResponseWriter, r *http.Request, status int, data any) {
	writeJSONResponse(w, status, envelope{
		Code:      0,
		Data:      data,
		Message:   "ok",
		RequestID: requestID(r),
	})
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	var appError *apperr.Error
	if errors.As(err, &appError) {
		writeJSONResponse(w, appError.Status, envelope{
			Code:      appError.Code,
			Data:      nil,
			Message:   appError.Message,
			RequestID: requestID(r),
		})
		return
	}
	writeJSONResponse(w, http.StatusInternalServerError, envelope{
		Code:      5000,
		Data:      nil,
		Message:   "服务暂时不可用，请稍后重试",
		RequestID: requestID(r),
	})
}

func writeJSONResponse(w http.ResponseWriter, status int, value any) {
	body, err := json.Marshal(value)
	if err != nil {
		slog.Error("encode response", "error", err)
		status = http.StatusInternalServerError
		id := "unavailable"
		if response, ok := value.(envelope); ok {
			id = response.RequestID
		}
		body, _ = json.Marshal(envelope{Code: 5000, Data: nil, Message: "响应无法生成", RequestID: id})
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(append(body, '\n'))
}

func decodeJSON[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var value T
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&value); err != nil {
		return value, apperr.BadRequest("请求内容格式不正确")
	}
	return value, nil
}

func decodeStrictJSON[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var value T
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return value, apperr.BadRequest("请求内容格式不正确或包含未知字段")
	}
	valueType := reflect.TypeOf((*T)(nil)).Elem()
	if err := validateStrictJSONDocument(body, valueType); err != nil {
		if errors.Is(err, errStrictJSONTrailing) {
			return value, apperr.BadRequest("请求只能包含一个 JSON 对象")
		}
		return value, apperr.BadRequest("请求内容格式不正确或包含未知字段")
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&value); err != nil {
		return value, apperr.BadRequest("请求内容格式不正确或包含未知字段")
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return value, apperr.BadRequest("请求只能包含一个 JSON 对象")
	}
	return value, nil
}

var (
	errStrictJSONUnknown   = errors.New("strict JSON contains an unknown field")
	errStrictJSONDuplicate = errors.New("strict JSON contains a duplicate field")
	errStrictJSONTrailing  = errors.New("strict JSON contains trailing content")
	jsonUnmarshalerType    = reflect.TypeOf((*json.Unmarshaler)(nil)).Elem()
)

func validateStrictJSONDocument(body []byte, valueType reflect.Type) error {
	decoder := json.NewDecoder(bytes.NewReader(body))
	if err := validateStrictJSONValue(decoder, valueType); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errStrictJSONTrailing
	}
	return nil
}

func validateStrictJSONValue(decoder *json.Decoder, valueType reflect.Type) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	for valueType != nil && valueType.Kind() == reflect.Ptr {
		valueType = valueType.Elem()
	}
	if token == nil || valueType == nil || valueType.Kind() == reflect.Interface || strictJSONHasCustomDecoder(valueType) {
		return validateStrictJSONGenericToken(decoder, token)
	}
	switch valueType.Kind() {
	case reflect.Struct:
		if delim, ok := token.(json.Delim); ok && delim == '{' {
			return validateStrictJSONObject(decoder, strictJSONFields(valueType), nil)
		}
	case reflect.Slice, reflect.Array:
		if delim, ok := token.(json.Delim); ok && delim == '[' {
			for decoder.More() {
				if err := validateStrictJSONValue(decoder, valueType.Elem()); err != nil {
					return err
				}
			}
			return consumeStrictJSONDelimiter(decoder, ']')
		}
	case reflect.Map:
		if delim, ok := token.(json.Delim); ok && delim == '{' {
			return validateStrictJSONObject(decoder, nil, valueType.Elem())
		}
	}
	return validateStrictJSONGenericToken(decoder, token)
}

func validateStrictJSONGenericToken(decoder *json.Decoder, token json.Token) error {
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		return validateStrictJSONObject(decoder, nil, nil)
	case '[':
		for decoder.More() {
			if err := validateStrictJSONGenericValue(decoder); err != nil {
				return err
			}
		}
		return consumeStrictJSONDelimiter(decoder, ']')
	default:
		return nil
	}
}

func validateStrictJSONGenericValue(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	return validateStrictJSONGenericToken(decoder, token)
}

func validateStrictJSONObject(decoder *json.Decoder, fields map[string]reflect.Type, mapValueType reflect.Type) error {
	seen := make(map[string]struct{})
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		key, ok := token.(string)
		if !ok {
			return errors.New("strict JSON object key is not a string")
		}
		if _, exists := seen[key]; exists {
			return errStrictJSONDuplicate
		}
		seen[key] = struct{}{}
		if fields != nil {
			fieldType, exists := fields[key]
			if !exists {
				return errStrictJSONUnknown
			}
			if err := validateStrictJSONValue(decoder, fieldType); err != nil {
				return err
			}
			continue
		}
		if mapValueType != nil {
			if err := validateStrictJSONValue(decoder, mapValueType); err != nil {
				return err
			}
			continue
		}
		if err := validateStrictJSONGenericValue(decoder); err != nil {
			return err
		}
	}
	return consumeStrictJSONDelimiter(decoder, '}')
}

func consumeStrictJSONDelimiter(decoder *json.Decoder, expected json.Delim) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delim, ok := token.(json.Delim)
	if !ok || delim != expected {
		return errors.New("strict JSON delimiter does not match")
	}
	return nil
}

func strictJSONHasCustomDecoder(valueType reflect.Type) bool {
	if valueType.Implements(jsonUnmarshalerType) {
		return true
	}
	return valueType.Kind() != reflect.Ptr && reflect.PointerTo(valueType).Implements(jsonUnmarshalerType)
}

func strictJSONFields(valueType reflect.Type) map[string]reflect.Type {
	fields := make(map[string]reflect.Type)
	visiting := make(map[reflect.Type]bool)
	collectStrictJSONFields(valueType, fields, visiting)
	return fields
}

func collectStrictJSONFields(valueType reflect.Type, fields map[string]reflect.Type, visiting map[reflect.Type]bool) {
	if visiting[valueType] {
		return
	}
	visiting[valueType] = true
	defer delete(visiting, valueType)

	embedded := make([]reflect.Type, 0)
	for index := 0; index < valueType.NumField(); index++ {
		field := valueType.Field(index)
		if field.PkgPath != "" && !field.Anonymous {
			continue
		}
		name, tagged, included := strictJSONFieldName(field)
		if !included {
			continue
		}
		fieldType := field.Type
		for fieldType.Kind() == reflect.Ptr {
			fieldType = fieldType.Elem()
		}
		if field.Anonymous && !tagged && fieldType.Kind() == reflect.Struct {
			embedded = append(embedded, fieldType)
			continue
		}
		fields[name] = field.Type
	}
	for _, fieldType := range embedded {
		nested := make(map[string]reflect.Type)
		collectStrictJSONFields(fieldType, nested, visiting)
		for nestedName, nestedType := range nested {
			if _, exists := fields[nestedName]; !exists {
				fields[nestedName] = nestedType
			}
		}
	}
}

func strictJSONFieldName(field reflect.StructField) (string, bool, bool) {
	tag := field.Tag.Get("json")
	name, _, _ := strings.Cut(tag, ",")
	if name == "-" {
		return "", false, false
	}
	tagged := name != ""
	if name == "" {
		name = field.Name
	}
	return name, tagged, true
}
