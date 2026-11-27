// Copyright IBM Corp. 2025, 2026
// SPDX-License-Identifier: BUSL-1.1

package functions

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/hashicorp/consul-mcp-server/pkg/client"
	log "github.com/sirupsen/logrus"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// Write tools in this file are only registered when CONSUL_MCP_ENABLE_WRITE=true.

func PutKVTool(logger *log.Logger) server.ServerTool {
	tool := mcp.NewTool("kv_put",
		mcp.WithDescription("Creates or updates a key in the Consul KV store. Returns 'true' if the write succeeded, 'false' if a check-and-set (cas) condition failed."),
		mcp.WithTitleAnnotation("Create or update a key in the Consul KV store"),
		mcp.WithOpenWorldHintAnnotation(false),
		mcp.WithReadOnlyHintAnnotation(false),
		mcp.WithDestructiveHintAnnotation(true),
		mcp.WithIdempotentHintAnnotation(true),
		mcp.WithString("key",
			mcp.Description("The key to write. Must not be empty."),
			mcp.Required(),
		),
		mcp.WithString("value",
			mcp.Description("The value to store, as plain text (not base64)."),
			mcp.Required(),
		),
		mcp.WithString("cas",
			mcp.Description("Check-and-set: only write if the key's current ModifyIndex equals this value. Use '0' to write only if the key does not exist yet."),
		),
		mcp.WithString("flags",
			mcp.Description("Optional unsigned integer flags to store with the key."),
		),
		mcp.WithString("admin_partition",
			mcp.Description("The consul admin partition to use."),
			mcp.DefaultString("default"),
		),
		mcp.WithString("namespace",
			mcp.Description("The consul namespace to use."),
			mcp.DefaultString("default"),
		),
		mcp.WithString("dc",
			mcp.Description("The datacenter to write to. If not provided, the datacenter of the agent is used."),
		),
	)
	return server.ServerTool{
		Tool: tool,
		Handler: func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return putKVHandler(ctx, request, logger)
		},
	}
}

func putKVHandler(ctx context.Context, request mcp.CallToolRequest, logger *log.Logger) (*mcp.CallToolResult, error) {
	key, err := request.RequireString("key")
	if err != nil || strings.Trim(key, "/ ") == "" {
		return mcp.NewToolResultError("key is required and must not be empty"), nil
	}
	value, err := request.RequireString("value")
	if err != nil {
		return mcp.NewToolResultError("value is required"), nil
	}

	queryParams := writeQueryParams(request)
	if cas := request.GetString("cas", ""); cas != "" {
		queryParams.Set("cas", cas)
	}
	if flags := request.GetString("flags", ""); flags != "" {
		queryParams.Set("flags", flags)
	}

	consulClient, err := client.GetGetConsulHttpClientFromContext(ctx, logger)
	if err != nil {
		logger.WithError(err).Error("failed to get http client for consul API")
		return mcp.NewToolResultError(fmt.Sprintf("failed to get http client for consul API: %v", err)), nil
	}

	resp, err := consulClient.PutRaw(kvPath(key), queryParams, []byte(value))
	if err != nil {
		logger.WithError(err).Errorf("writing key '%s' to consul KV store", key)
		return mcp.NewToolResultError(fmt.Sprintf("writing key '%s' to consul KV store: %v", key, err)), nil
	}
	return mcp.NewToolResultText(strings.TrimSpace(string(resp))), nil
}

func DeleteKVTool(logger *log.Logger) server.ServerTool {
	tool := mcp.NewTool("kv_delete",
		mcp.WithDescription("Deletes a key from the Consul KV store, or every key under a prefix when recurse is 'true'. Returns 'true' on success, 'false' if a check-and-set (cas) condition failed."),
		mcp.WithTitleAnnotation("Delete a key or prefix from the Consul KV store"),
		mcp.WithOpenWorldHintAnnotation(false),
		mcp.WithReadOnlyHintAnnotation(false),
		mcp.WithDestructiveHintAnnotation(true),
		mcp.WithIdempotentHintAnnotation(true),
		mcp.WithString("key",
			mcp.Description("The key (or prefix, with recurse) to delete. Must not be empty."),
			mcp.Required(),
		),
		mcp.WithString("recurse",
			mcp.Description("Set to 'true' to delete every key under the given prefix."),
			mcp.DefaultString("false"),
		),
		mcp.WithString("cas",
			mcp.Description("Check-and-set: only delete if the key's current ModifyIndex equals this value. Not allowed with recurse."),
		),
		mcp.WithString("admin_partition",
			mcp.Description("The consul admin partition to use."),
			mcp.DefaultString("default"),
		),
		mcp.WithString("namespace",
			mcp.Description("The consul namespace to use."),
			mcp.DefaultString("default"),
		),
		mcp.WithString("dc",
			mcp.Description("The datacenter to delete from. If not provided, the datacenter of the agent is used."),
		),
	)
	return server.ServerTool{
		Tool: tool,
		Handler: func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return deleteKVHandler(ctx, request, logger)
		},
	}
}

func deleteKVHandler(ctx context.Context, request mcp.CallToolRequest, logger *log.Logger) (*mcp.CallToolResult, error) {
	key, err := request.RequireString("key")
	// Refuse an empty key: with recurse it would wipe the whole KV store.
	if err != nil || strings.Trim(key, "/ ") == "" {
		return mcp.NewToolResultError("key is required and must not be empty"), nil
	}

	recurse := strings.EqualFold(request.GetString("recurse", "false"), "true")
	cas := request.GetString("cas", "")
	if recurse && cas != "" {
		return mcp.NewToolResultError("cas cannot be combined with recurse"), nil
	}

	queryParams := writeQueryParams(request)
	if recurse {
		queryParams.Set("recurse", "true")
	}
	if cas != "" {
		queryParams.Set("cas", cas)
	}

	consulClient, err := client.GetGetConsulHttpClientFromContext(ctx, logger)
	if err != nil {
		logger.WithError(err).Error("failed to get http client for consul API")
		return mcp.NewToolResultError(fmt.Sprintf("failed to get http client for consul API: %v", err)), nil
	}

	resp, err := consulClient.Delete(kvPath(key), queryParams)
	if err != nil {
		logger.WithError(err).Errorf("deleting key '%s' from consul KV store", key)
		return mcp.NewToolResultError(fmt.Sprintf("deleting key '%s' from consul KV store: %v", key, err)), nil
	}
	return mcp.NewToolResultText(strings.TrimSpace(string(resp))), nil
}

func writeQueryParams(request mcp.CallToolRequest) url.Values {
	queryParams := url.Values{
		"partition": {request.GetString("admin_partition", "default")},
		"ns":        {request.GetString("namespace", "default")},
	}
	if dc := request.GetString("dc", ""); dc != "" {
		queryParams.Set("dc", dc)
	}
	return queryParams
}

// kvPath builds the KV API path, escaping each key segment so characters like '?' or '#'
// cannot alter the request URL.
func kvPath(key string) string {
	segments := strings.Split(strings.TrimPrefix(key, "/"), "/")
	for i, s := range segments {
		segments[i] = url.PathEscape(s)
	}
	return "kv/" + strings.Join(segments, "/")
}
