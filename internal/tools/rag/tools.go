package rag

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/sashabaranov/go-openai"

	"github.com/wmentor/go-magnetar/internal/config"
	"github.com/wmentor/go-magnetar/internal/http/requester"
	"github.com/wmentor/go-magnetar/internal/printer"
)

// contentUUID derives a deterministic UUID v5 from the text content.
// Using uuid.NameSpaceDNS as the namespace gives a stable, collision-resistant
// identifier: identical content always maps to the same UUID, so upserting the
// same chunk twice is idempotent (Qdrant overwrites the existing point).
func ContentUUID(content string) string {
	return uuid.NewSHA1(uuid.NameSpaceDNS, []byte(content)).String()
}

// Embed returns the embedding vector for the given text and the number of prompt tokens used.
func Embed(ctx context.Context, embedClient *openai.Client, model string, text string) ([]float32, int, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	resp, err := embedClient.CreateEmbeddings(ctx, openai.EmbeddingRequest{
		Input: []string{text},
		Model: openai.EmbeddingModel(model),
	})
	if err != nil {
		return nil, 0, fmt.Errorf("rag: embedding failed: %w", err)
	}

	if len(resp.Data) == 0 {
		return nil, 0, fmt.Errorf("rag: empty embedding response")
	}

	return resp.Data[0].Embedding, resp.Usage.PromptTokens, nil
}

// NewEmbeddingClient creates a new OpenAI client configured for RAG embeddings.
func NewEmbeddingClient(cfg *config.Config, p printer.Printer) *openai.Client {
	var apiKey, baseURL string
	if cfg != nil {
		apiKey = cfg.String("rag.llm.api_key")
		baseURL = cfg.String("rag.llm.base_url")
	}
	embedCfg := openai.DefaultConfig(apiKey)
	embedCfg.BaseURL = baseURL
	embedCfg.HTTPClient = requester.NewFactory(cfg, p).GetRetrier()
	return openai.NewClientWithConfig(embedCfg)
}
