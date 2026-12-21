package backend

import (
	"bufio"
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The draft file uploads extension of MCP lets apps send files the user picked, inline in the call or to an upload
// link: https://github.com/modelcontextprotocol/experimental-ext-file-uploads. It is a draft, so all of it is here.
const (
	filesExtension = "io.modelcontextprotocol/files"
	uploadFileTool = "upload_file"
	// maxInlineBytes is how much a call may carry inline in all, enough for every picture.
	maxInlineBytes = 8 << 20
)

// fileInput is a file argument of the extension.
type fileInput struct {
	ID       string  `json:"id"`
	Name     string  `json:"name,omitempty"`
	MimeType string  `json:"mimeType"`
	Size     int64   `json:"size"`
	Data     *string `json:"data,omitempty"`
}

type uploadFileArgs struct {
	EditLink string    `json:"edit_link"`
	File     fileInput `json:"file"`
}

var fileTypes = []string{"image/jpeg", "image/png", "image/webp", "image/gif", "audio/mpeg", "audio/mp4", "audio/aac", "audio/wav", "audio/ogg", "audio/flac", "audio/webm"}

func (s *Server) addUploadFileTool(server *mcp.Server) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"edit_link": map[string]any{"type": "string", "description": "the edit link of the wrapped"},
			"file": map[string]any{
				"type":        "object",
				"description": "a picture or song the user picked",
				"x-mcp-file":  map[string]any{"accept": fileTypes, "maxSize": max(s.Config.Limits.ImageSize, s.Config.Limits.AudioSize) << 20},
				"properties": map[string]any{
					"id":       map[string]any{"type": "string", "minLength": 1, "maxLength": 128},
					"name":     map[string]any{"type": "string"},
					"mimeType": map[string]any{"type": "string"},
					"size":     map[string]any{"type": "integer", "minimum": 0},
					"digest": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"algorithm": map[string]any{"const": "sha-256"},
							"value":     map[string]any{"type": "string"},
						},
						"required": []string{"algorithm", "value"},
					},
					"data": map[string]any{"type": "string"},
				},
				"required": []string{"id", "mimeType", "size"},
			},
		},
		"required": []string{"edit_link", "file"},
	}
	server.AddTool(&mcp.Tool{
		Name:         uploadFileTool,
		Title:        "Upload a picture or song",
		Description:  "Adds a picture or song the user picked to the wrapped and returns its id, for the slides or the music.",
		InputSchema:  schema,
		OutputSchema: outputSchema[fileOutput](),
		Annotations:  hints(false, false, false, false),
	}, s.toolUploadFile)
}

// filterFileTools hides upload_file from apps that didn't declare the extension, since they can't fill its argument.
func filterFileTools(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		res, err := next(ctx, method, req)
		list, ok := res.(*mcp.ListToolsResult)
		if err != nil || !ok {
			return res, err
		}
		if r, ok := req.(*mcp.ListToolsRequest); ok && declaresFiles(r.ClientCapabilities()) == nil {
			list.Tools = slices.DeleteFunc(slices.Clone(list.Tools), func(t *mcp.Tool) bool { return t.Name == uploadFileTool })
		}
		return list, nil
	}
}

// declaresFiles returns the settings of the extension a request declared, nil without them.
func declaresFiles(caps *mcp.ClientCapabilities) map[string]any {
	if caps == nil {
		return nil
	}
	settings, _ := caps.Extensions[filesExtension].(map[string]any)
	if settings == nil && caps.Extensions[filesExtension] != nil {
		// Declared, but not as an object: like empty settings.
		return map[string]any{}
	}
	return settings
}

func (s *Server) toolUploadFile(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var args uploadFileArgs
	if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
		return toolError(ctx, userError{errors.New("the arguments don't fit the schema of upload_file")}), nil
	}
	if req.Params.RequestState != "" {
		return s.finishUpload(ctx, req, args)
	}

	file := args.File
	project, err := s.projectOf(ctx, args.EditLink)
	if err != nil {
		return toolError(ctx, userErrorIf(err)), nil
	}
	if file.ID == "" || len(file.ID) > 128 || file.Size < 0 {
		return toolError(ctx, userError{errors.New("the file argument is incomplete")}), nil
	}
	if file.Size == 0 {
		return toolError(ctx, userError{errors.New("this file is empty")}), nil
	}
	limit := max(s.Config.Limits.ImageSize, s.Config.Limits.AudioSize) << 20
	if file.Size > limit || (strings.HasPrefix(file.MimeType, "image/") && file.Size > s.Config.Limits.ImageSize<<20) {
		return toolError(ctx, userError{fmt.Errorf("this file is too large: pictures can have %d MB, songs %d MB", s.Config.Limits.ImageSize, s.Config.Limits.AudioSize)}), nil
	}
	if !slices.Contains(fileTypes, file.MimeType) && file.MimeType != "application/octet-stream" {
		return toolError(ctx, userError{errors.New("only pictures (JPEG, PNG, WebP, GIF) and songs work here")}), nil
	}
	if !s.mcpUploads.allow(mcpClientAddr(ctx)) {
		return toolError(ctx, userError{errors.New("a lot of files were added from here, please try again later")}), nil
	}

	if file.Data != nil {
		return s.inlineUpload(ctx, project, file), nil
	}
	if declaresFiles(req.ClientCapabilities())["upload"] == nil {
		data, _ := json.Marshal(mcp.MissingRequiredClientCapabilityData{RequiredCapabilities: &mcp.ClientCapabilities{
			Extensions: map[string]any{filesExtension: map[string]any{"upload": map[string]any{}}},
		}})
		return nil, &jsonrpc.Error{Code: mcp.CodeMissingRequiredClientCapabilities, Message: "upload_file needs the upload setting of " + filesExtension + " for files without data", Data: data}
	}
	if message, err := s.noRoom(ctx, project, file.Size); err != nil {
		return toolError(ctx, err), nil
	} else if message != "" {
		return toolError(ctx, userError{errors.New(message)}), nil
	}

	// The file goes to an upload link of its own size. The state remembers it for the retry.
	code, expires := s.uploadLinks.create(project, file.Size, time.Now())
	state, err := s.sealState(uploadState{Tool: uploadFileTool, Args: argsHash(req.Params.Arguments), Project: project, File: file.ID, Code: code, Expires: expires.Unix()})
	if err != nil {
		return toolError(ctx, err), nil
	}
	return &mcp.CallToolResult{
		RequestState: state,
		Meta: mcp.Meta{filesExtension: map[string]any{"uploads": []map[string]any{{
			"fileId":      file.ID,
			"url":         s.Config.Backend.PublicURL + "/api/uploads/" + code,
			"method":      "PUT",
			"credentials": "omit",
			"expiresAt":   expires.UTC().Format(time.RFC3339),
		}}}},
	}, nil
}

func (s *Server) inlineUpload(ctx context.Context, project string, file fileInput) *mcp.CallToolResult {
	if len(*file.Data) > base64.StdEncoding.EncodedLen(maxInlineBytes) {
		return toolError(ctx, userError{fmt.Errorf("inline files can have at most %d MB", maxInlineBytes>>20)})
	}
	data, err := base64.StdEncoding.DecodeString(*file.Data)
	if err != nil {
		if data, err = base64.RawStdEncoding.DecodeString(*file.Data); err != nil {
			return toolError(ctx, userError{errors.New("the data of the file isn't base64")})
		}
	}
	if int64(len(data)) != file.Size {
		return toolError(ctx, userError{errors.New("the data of the file doesn't have the size that was announced")})
	}
	body := bufio.NewReader(bytes.NewReader(data))
	kind := fileKind(body)
	if kind == "" {
		return toolError(ctx, userError{errors.New("this is neither a picture (JPEG, PNG, WebP or GIF) nor a song this website can play")})
	}
	id := newAssetID(kind)
	if _, err = s.storeAsset(ctx, project, id, body, file.Size); err != nil {
		return toolError(ctx, err)
	}
	return structured(fileAnswer(id))
}

// finishUpload answers the retry after an upload link was used.
func (s *Server) finishUpload(ctx context.Context, req *mcp.CallToolRequest, args uploadFileArgs) (*mcp.CallToolResult, error) {
	state, err := s.openState(req.Params.RequestState)
	if err != nil || state.Tool != uploadFileTool || state.Args != argsHash(req.Params.Arguments) || state.File != args.File.ID || time.Now().Unix() > state.Expires {
		return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "invalid or expired requestState"}
	}
	asset := s.uploadLinks.asset(state.Code, state.Project)
	if asset == "" {
		return toolError(ctx, userError{errors.New("the file didn't arrive, so nothing was added")}), nil
	}
	// Running this twice is harmless: it answers with the same file.
	return structured(fileAnswer(asset)), nil
}

// uploadState is what the retry has to know. It is encrypted, so the client can neither read nor change it.
type uploadState struct {
	Tool    string `json:"t"`
	Args    string `json:"a"`
	Project string `json:"p"`
	File    string `json:"f"`
	Code    string `json:"c"`
	Expires int64  `json:"e"`
}

// argsHash is the same for the same arguments, whatever the order of their keys and the spelling of numbers.
func argsHash(raw json.RawMessage) string {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return ""
	}
	data, _ := json.Marshal(v)
	sum := sha256.Sum256(data)
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (s *Server) stateCipher() (cipher.AEAD, error) {
	block, err := aes.NewCipher(s.stateKey[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func (s *Server) sealState(state uploadState) (string, error) {
	aead, err := s.stateCipher()
	if err != nil {
		return "", err
	}
	plain, _ := json.Marshal(state)
	nonce := make([]byte, aead.NonceSize())
	_, _ = rand.Read(nonce)
	return base64.RawURLEncoding.EncodeToString(aead.Seal(nonce, nonce, plain, nil)), nil
}

func (s *Server) openState(sealed string) (uploadState, error) {
	var state uploadState
	aead, err := s.stateCipher()
	if err != nil {
		return state, err
	}
	data, err := base64.RawURLEncoding.DecodeString(sealed)
	if err != nil || len(data) < aead.NonceSize() {
		return state, errors.New("invalid state")
	}
	plain, err := aead.Open(nil, data[:aead.NonceSize()], data[aead.NonceSize():], nil)
	if err != nil {
		return state, err
	}
	return state, json.Unmarshal(plain, &state)
}
