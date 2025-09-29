package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/drive/v3"
	"google.golang.org/api/option"
	"gopkg.in/yaml.v3"
)

// ========================================
// ESTRUTURAS DE DADOS PRINCIPAIS
// ========================================

// VideoProject representa um projeto completo de geração de vídeo
// Contém todos os metadados, status e resultados do pipeline
type VideoProject struct {
	ID          string            `json:"id"`           // ID único do projeto
	Name        string            `json:"name"`         // Nome descritivo do projeto
	Status      string            `json:"status"`       // Status atual: iniciado, processando, completo, erro
	Takes       []Take            `json:"takes"`        // Lista de takes/cenas geradas
	FinalVideo  string            `json:"final_video"`  // URL do vídeo final editado
	Pipeline    string            `json:"pipeline"`     // Descrição do pipeline usado
	Metadata    map[string]string `json:"metadata"`     // Metadados adicionais
	CreatedAt   time.Time         `json:"created_at"`   // Timestamp de criação
	CompletedAt *time.Time        `json:"completed_at"` // Timestamp de conclusão
}

// Take representa uma cena individual do vídeo
// Cada take pode ter múltiplos prompts e vídeos gerados
type Take struct {
	Number      int             `json:"number"`       // Número sequencial do take
	Script      string          `json:"script"`       // Roteiro/descrição textual
	Prompts     []VideoPrompt   `json:"prompts"`      // Prompts estruturados para geração
	VideoURLs   []string        `json:"video_urls"`   // URLs dos vídeos gerados
	Status      string          `json:"status"`       // Status: pendente, processando, completo
	ProcessedBy []string        `json:"processed_by"` // Lista de modelos que processaram este take
}

// VideoPrompt estrutura detalhada para geração de vídeo
// Contém todos os parâmetros necessários para os modelos de vídeo
type VideoPrompt struct {
	Scene       string                 `json:"scene"`       // Descrição detalhada da cena
	Camera      string                 `json:"camera"`      // Movimento e ângulo da câmera
	Action      string                 `json:"action"`      // Ações dos elementos na cena
	Style       string                 `json:"style"`       // Estilo visual (cinematográfico, anime, etc)
	Duration    int                    `json:"duration"`    // Duração em segundos
	Quality     string                 `json:"quality"`     // Qualidade: low, medium, high, ultra
	FPS         int                    `json:"fps"`         // Frames por segundo
	Resolution  string                 `json:"resolution"`  // Resolução (1920x1080, 4K, etc)
	Lighting    string                 `json:"lighting"`    // Descrição da iluminação
	Mood        string                 `json:"mood"`        // Atmosfera/mood da cena
	Audio       string                 `json:"audio"`       // Descrição do áudio/música
	Transitions string                 `json:"transitions"` // Transições entre cenas
	Metadata    map[string]interface{} `json:"metadata"`    // Metadados adicionais
}

// ========================================
// SISTEMA DE CONFIGURAÇÃO CENTRALIZADA
// ========================================

// ModelConfig armazena todas as configurações de um modelo específico
type ModelConfig struct {
	Name           string                 `yaml:"name" json:"name"`                       // Nome do modelo
	Type           string                 `yaml:"type" json:"type"`                       // Tipo: text, video, editor
	Model          string                 `yaml:"model" json:"model"`                     // Versão específica do modelo
	APIKey         string                 `yaml:"api_key" json:"api_key"`                 // Chave de API
	BaseURL        string                 `yaml:"base_url" json:"base_url"`               // URL base da API
	SystemPrompt   string                 `yaml:"system_prompt" json:"system_prompt"`     // System prompt para o modelo
	Temperature    float32                `yaml:"temperature" json:"temperature"`         // Temperatura para geração
	MaxTokens      int                    `yaml:"max_tokens" json:"max_tokens"`           // Máximo de tokens
	TopP           float32                `yaml:"top_p" json:"top_p"`                     // Top-p sampling
	FrequencyPen   float32                `yaml:"frequency_penalty" json:"frequency_pen"` // Penalidade de frequência
	PresencePen    float32                `yaml:"presence_penalty" json:"presence_pen"`   // Penalidade de presença
	Timeout        int                    `yaml:"timeout" json:"timeout"`                 // Timeout em segundos
	RetryAttempts  int                    `yaml:"retry_attempts" json:"retry_attempts"`   // Tentativas de retry
	Parameters     map[string]interface{} `yaml:"parameters" json:"parameters"`           // Parâmetros adicionais
	ResearchMode   bool                   `yaml:"research_mode" json:"research_mode"`     // Modo de pesquisa profunda
	ResearchConfig ResearchConfig         `yaml:"research_config" json:"research_config"` // Configuração de pesquisa
}

// ResearchConfig configuração para modo de pesquisa profunda
type ResearchConfig struct {
	Enabled       bool     `yaml:"enabled" json:"enabled"`               // Se pesquisa está habilitada
	SearchQueries []string `yaml:"search_queries" json:"search_queries"` // Queries de pesquisa
	MaxResults    int      `yaml:"max_results" json:"max_results"`       // Máximo de resultados
	Sources       []string `yaml:"sources" json:"sources"`               // Fontes específicas
	DeepAnalysis  bool     `yaml:"deep_analysis" json:"deep_analysis"`   // Análise profunda
}

// PipelineConfig armazena toda a configuração do pipeline
type PipelineConfig struct {
	Models        map[string]ModelConfig `yaml:"models" json:"models"`               // Configurações de todos os modelos
	RandomPrompts []string               `yaml:"random_prompts" json:"random_prompts"` // Prompts aleatórios
	DriveFolderID string                 `yaml:"drive_folder_id" json:"drive_folder_id"` // ID da pasta do Drive
	DefaultFlow   []string               `yaml:"default_flow" json:"default_flow"`     // Fluxo padrão de modelos
	Workflows     map[string]Workflow    `yaml:"workflows" json:"workflows"`           // Workflows predefinidos
}

// Workflow representa um fluxo de trabalho predefinido
type Workflow struct {
	Name        string      `yaml:"name" json:"name"`               // Nome do workflow
	Description string      `yaml:"description" json:"description"` // Descrição
	Steps       []StepConfig `yaml:"steps" json:"steps"`             // Passos do workflow
	Enabled     bool        `yaml:"enabled" json:"enabled"`         // Se está habilitado
}

// StepConfig configuração de um passo no workflow
type StepConfig struct {
	Model      string                 `yaml:"model" json:"model"`           // Modelo a usar
	Action     string                 `yaml:"action" json:"action"`         // Ação: generate, enhance, edit
	Input      string                 `yaml:"input" json:"input"`           // De onde vem o input
	Output     string                 `yaml:"output" json:"output"`         // Para onde vai o output
	Parameters map[string]interface{} `yaml:"parameters" json:"parameters"` // Parâmetros específicos
	Condition  string                 `yaml:"condition" json:"condition"`   // Condição para executar
}

// ========================================
// INTERFACE BASE PARA COMPOSIÇÃO
// ========================================

// PipelineStep interface que todos os passos do pipeline devem implementar
type PipelineStep interface {
	// GetName retorna o nome identificador do step
	GetName() string
	
	// GetType retorna o tipo do step (text, video, editor, etc)
	GetType() string
	
	// Process executa o processamento do step
	Process(ctx context.Context, input interface{}, config ModelConfig) (interface{}, error)
	
	// Validate valida se o input é válido para este step
	Validate(input interface{}) error
	
	// GetConfig retorna a configuração atual do step
	GetConfig() ModelConfig
	
	// SetConfig define uma nova configuração
	SetConfig(config ModelConfig)
}

// ========================================
// IMPLEMENTAÇÃO BASE DO STEP
// ========================================

// BaseStep implementação base que pode ser embebida em steps específicos
type BaseStep struct {
	Name       string      // Nome do step
	Type       string      // Tipo do step
	Config     ModelConfig // Configuração do modelo
	HTTPClient *http.Client // Cliente HTTP reutilizável
}

// GetName retorna o nome do step
func (b *BaseStep) GetName() string {
	return b.Name
}

// GetType retorna o tipo do step
func (b *BaseStep) GetType() string {
	return b.Type
}

// GetConfig retorna a configuração
func (b *BaseStep) GetConfig() ModelConfig {
	return b.Config
}

// SetConfig define nova configuração
func (b *BaseStep) SetConfig(config ModelConfig) {
	b.Config = config
}

// Validate validação base (pode ser sobrescrita)
func (b *BaseStep) Validate(input interface{}) error {
	if input == nil {
		return fmt.Errorf("input não pode ser nil")
	}
	return nil
}

// ========================================
// CLIENTE GPT-5 (OPENAI)
// ========================================

// GPTStep implementa o step para GPT-5
type GPTStep struct {
	BaseStep
}

// NewGPTStep cria um novo step GPT
func NewGPTStep(config ModelConfig) *GPTStep {
	return &GPTStep{
		BaseStep: BaseStep{
			Name:       "GPT-5",
			Type:       "text",
			Config:     config,
			HTTPClient: &http.Client{Timeout: time.Duration(config.Timeout) * time.Second},
		},
	}
}

// Process executa a geração de texto com GPT
func (g *GPTStep) Process(ctx context.Context, input interface{}, config ModelConfig) (interface{}, error) {
	// Se tiver configuração específica, usar ela
	if config.Name != "" {
		g.Config = config
	}
	
	// Determinar o tipo de input e processar adequadamente
	switch v := input.(type) {
	case string:
		return g.generateFromPrompt(ctx, v)
	case []string:
		return g.generateMultiple(ctx, v)
	case map[string]interface{}:
		return g.generateFromStructured(ctx, v)
	default:
		return nil, fmt.Errorf("tipo de input não suportado: %T", input)
	}
}

// generateFromPrompt gera texto a partir de um prompt simples
func (g *GPTStep) generateFromPrompt(ctx context.Context, prompt string) ([]string, error) {
	// Construir o payload da requisição
	payload := map[string]interface{}{
		"model": g.Config.Model, // Usar o modelo configurado
		"messages": []map[string]string{
			{"role": "system", "content": g.Config.SystemPrompt},
			{"role": "user", "content": prompt},
		},
		"temperature":       g.Config.Temperature,
		"max_tokens":        g.Config.MaxTokens,
		"top_p":             g.Config.TopP,
		"frequency_penalty": g.Config.FrequencyPen,
		"presence_penalty":  g.Config.PresencePen,
	}
	
	// Se modo pesquisa estiver ativo, adicionar contexto de pesquisa
	if g.Config.ResearchMode {
		researchContext := g.performResearch(ctx, prompt)
		payload["messages"] = append(payload["messages"].([]map[string]string), 
			map[string]string{"role": "system", "content": "Research context: " + researchContext})
	}
	
	// Fazer a requisição
	jsonData, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, "POST", g.Config.BaseURL+"/chat/completions", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("erro ao criar requisição: %w", err)
	}
	
	req.Header.Set("Authorization", "Bearer "+g.Config.APIKey)
	req.Header.Set("Content-Type", "application/json")
	
	// Executar com retry
	var resp *http.Response
	for attempt := 0; attempt <= g.Config.RetryAttempts; attempt++ {
		resp, err = g.HTTPClient.Do(req)
		if err == nil && resp.StatusCode == 200 {
			break
		}
		if attempt < g.Config.RetryAttempts {
			time.Sleep(time.Second * time.Duration(attempt+1))
			log.Printf("Tentativa %d/%d falhou, retentando...", attempt+1, g.Config.RetryAttempts)
		}
	}
	
	if err != nil {
		return nil, fmt.Errorf("erro na requisição após %d tentativas: %w", g.Config.RetryAttempts, err)
	}
	defer resp.Body.Close()
	
	// Parsear resposta
	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("erro ao decodificar resposta: %w", err)
	}
	
	// Extrair conteúdo
	choices, ok := result["choices"].([]interface{})
	if !ok || len(choices) == 0 {
		return nil, fmt.Errorf("resposta inválida do GPT")
	}
	
	message := choices[0].(map[string]interface{})["message"].(map[string]interface{})
	content := message["content"].(string)
	
	// Parsear takes do conteúdo
	takes := g.parseTakes(content)
	
	log.Printf("[GPT] Gerados %d takes com temperatura %.2f", len(takes), g.Config.Temperature)
	
	return takes, nil
}

// generateMultiple gera múltiplas respostas
func (g *GPTStep) generateMultiple(ctx context.Context, prompts []string) ([][]string, error) {
	var allTakes [][]string
	
	for i, prompt := range prompts {
		log.Printf("[GPT] Processando prompt %d/%d", i+1, len(prompts))
		takes, err := g.generateFromPrompt(ctx, prompt)
		if err != nil {
			return nil, fmt.Errorf("erro no prompt %d: %w", i+1, err)
		}
		allTakes = append(allTakes, takes)
	}
	
	return allTakes, nil
}

// generateFromStructured gera a partir de input estruturado
func (g *GPTStep) generateFromStructured(ctx context.Context, data map[string]interface{}) (interface{}, error) {
	// Extrair prompt do mapa
	prompt, ok := data["prompt"].(string)
	if !ok {
		return nil, fmt.Errorf("campo 'prompt' não encontrado no input estruturado")
	}
	
	// Verificar se há parâmetros adicionais
	if params, ok := data["parameters"].(map[string]interface{}); ok {
		// Aplicar parâmetros temporários
		if temp, ok := params["temperature"].(float32); ok {
			g.Config.Temperature = temp
		}
		if maxTokens, ok := params["max_tokens"].(int); ok {
			g.Config.MaxTokens = maxTokens
		}
	}
	
	return g.generateFromPrompt(ctx, prompt)
}

// performResearch executa pesquisa profunda se habilitado
func (g *GPTStep) performResearch(ctx context.Context, topic string) string {
	if !g.Config.ResearchMode || !g.Config.ResearchConfig.Enabled {
		return ""
	}
	
	log.Printf("[GPT] Executando pesquisa profunda sobre: %s", topic)
	
	// Simulação de pesquisa (implementar integração real com APIs de pesquisa)
	researchResults := fmt.Sprintf("Pesquisa sobre '%s': [dados contextuais relevantes]", topic)
	
	// Aqui você integraria com APIs reais como:
	// - Google Search API
	// - Wikipedia API
	// - APIs especializadas
	
	return researchResults
}

// parseTakes extrai takes do conteúdo gerado
func (g *GPTStep) parseTakes(content string) []string {
	// Parser melhorado para diferentes formatos de resposta
	var takes []string
	
	// Tentar parsear formato TAKE N:
	lines := bytes.Split([]byte(content), []byte("\n"))
	currentTake := ""
	
	for _, line := range lines {
		lineStr := string(bytes.TrimSpace(line))
		
		// Detectar início de novo take
		if len(lineStr) > 5 && (lineStr[:4] == "TAKE" || lineStr[:4] == "Take") {
			if currentTake != "" {
				takes = append(takes, currentTake)
			}
			currentTake = lineStr
		} else if currentTake != "" && lineStr != "" {
			// Adicionar linha ao take atual
			currentTake += "\n" + lineStr
		}
	}
	
	// Adicionar último take
	if currentTake != "" {
		takes = append(takes, currentTake)
	}
	
	// Se não encontrou takes no formato esperado, dividir por parágrafos
	if len(takes) == 0 {
		paragraphs := bytes.Split([]byte(content), []byte("\n\n"))
		for _, p := range paragraphs {
			if len(bytes.TrimSpace(p)) > 0 {
				takes = append(takes, string(p))
			}
		}
	}
	
	return takes
}

// ========================================
// CLIENTE CLAUDE OPUS 4.1
// ========================================

// ClaudeStep implementa o step para Claude
type ClaudeStep struct {
	BaseStep
}

// NewClaudeStep cria um novo step Claude
func NewClaudeStep(config ModelConfig) *ClaudeStep {
	return &ClaudeStep{
		BaseStep: BaseStep{
			Name:       "Claude Opus 4.1",
			Type:       "text",
			Config:     config,
			HTTPClient: &http.Client{Timeout: time.Duration(config.Timeout) * time.Second},
		},
	}
}

// Process processa input com Claude
func (c *ClaudeStep) Process(ctx context.Context, input interface{}, config ModelConfig) (interface{}, error) {
	if config.Name != "" {
		c.Config = config
	}
	
	switch v := input.(type) {
	case []string:
		return c.generatePrompts(ctx, v)
	case string:
		return c.processText(ctx, v)
	case []VideoPrompt:
		return c.enhancePrompts(ctx, v)
	default:
		return nil, fmt.Errorf("tipo de input não suportado para Claude: %T", input)
	}
}

// generatePrompts gera prompts de vídeo a partir de takes
func (c *ClaudeStep) generatePrompts(ctx context.Context, takes []string) ([]VideoPrompt, error) {
	var prompts []VideoPrompt
	
	for i, take := range takes {
		log.Printf("[Claude] Processando take %d/%d", i+1, len(takes))
		
		// Construir mensagem com contexto
		userMessage := fmt.Sprintf("%s\n\nTake %d: %s", c.Config.SystemPrompt, i+1, take)
		
		// Se modo pesquisa ativo, adicionar análise
		if c.Config.ResearchMode {
			analysis := c.analyzeContent(ctx, take)
			userMessage += "\n\nAnálise adicional: " + analysis
		}
		
		payload := map[string]interface{}{
			"model":      c.Config.Model,
			"max_tokens": c.Config.MaxTokens,
			"temperature": c.Config.Temperature,
			"messages": []map[string]string{
				{"role": "user", "content": userMessage},
			},
		}
		
		jsonData, _ := json.Marshal(payload)
		req, err := http.NewRequestWithContext(ctx, "POST", c.Config.BaseURL+"/messages", bytes.NewBuffer(jsonData))
		if err != nil {
			return nil, fmt.Errorf("erro ao criar requisição para Claude: %w", err)
		}
		
		req.Header.Set("x-api-key", c.Config.APIKey)
		req.Header.Set("anthropic-version", "2023-06-01")
		req.Header.Set("Content-Type", "application/json")
		
		resp, err := c.HTTPClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("erro na requisição para Claude: %w", err)
		}
		defer resp.Body.Close()
		
		var result map[string]interface{}
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
			return nil, fmt.Errorf("erro ao decodificar resposta do Claude: %w", err)
		}
		
		// Extrair conteúdo
		content := result["content"].([]interface{})[0].(map[string]interface{})["text"].(string)
		
		// Parsear JSON do prompt
		var prompt VideoPrompt
		if err := json.Unmarshal([]byte(content), &prompt); err != nil {
			// Se falhar, tentar parsear manualmente
			prompt = c.parsePromptFromText(content)
		}
		
		// Adicionar metadados
		prompt.Metadata = map[string]interface{}{
			"take_number": i + 1,
			"source_take": take,
			"processed_by": "Claude",
			"timestamp": time.Now().Unix(),
		}
		
		prompts = append(prompts, prompt)
	}
	
	log.Printf("[Claude] Gerados %d prompts de vídeo", len(prompts))
	
	return prompts, nil
}

// processText processa texto genérico
func (c *ClaudeStep) processText(ctx context.Context, text string) (string, error) {
	payload := map[string]interface{}{
		"model":       c.Config.Model,
		"max_tokens":  c.Config.MaxTokens,
		"temperature": c.Config.Temperature,
		"messages": []map[string]string{
			{"role": "user", "content": c.Config.SystemPrompt + "\n\n" + text},
		},
	}
	
	jsonData, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, "POST", c.Config.BaseURL+"/messages", bytes.NewBuffer(jsonData))
	if err != nil {
		return "", err
	}
	
	req.Header.Set("x-api-key", c.Config.APIKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("Content-Type", "application/json")
	
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	
	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	
	content := result["content"].([]interface{})[0].(map[string]interface{})["text"].(string)
	
	return content, nil
}

// enhancePrompts melhora prompts existentes
func (c *ClaudeStep) enhancePrompts(ctx context.Context, prompts []VideoPrompt) ([]VideoPrompt, error) {
	enhanced := make([]VideoPrompt, len(prompts))
	
	for i, prompt := range prompts {
		// Serializar prompt para texto
		promptJSON, _ := json.Marshal(prompt)
		
		enhancementRequest := fmt.Sprintf(
			"Aprimore este prompt de vídeo adicionando mais detalhes visuais, atmosfera e elementos cinematográficos:\n%s",
			string(promptJSON),
		)
		
		enhancedText, err := c.processText(ctx, enhancementRequest)
		if err != nil {
			log.Printf("[Claude] Erro ao aprimorar prompt %d: %v", i+1, err)
			enhanced[i] = prompt // Manter original se falhar
			continue
		}
		
		// Parsear prompt aprimorado
		if err := json.Unmarshal([]byte(enhancedText), &enhanced[i]); err != nil {
			enhanced[i] = prompt // Manter original se falhar parse
		}
	}
	
	return enhanced, nil
}

// analyzeContent analisa conteúdo para modo pesquisa
func (c *ClaudeStep) analyzeContent(ctx context.Context, content string) string {
	if !c.Config.ResearchMode {
		return ""
	}
	
	// Análise profunda do conteúdo
	analysis := fmt.Sprintf("Análise: Conteúdo com %d caracteres, sentiment: neutro", len(content))
	
	// Aqui você pode adicionar:
	// - Análise de sentimento
	// - Extração de entidades
	// - Classificação de tópicos
	// - Análise de complexidade
	
	return analysis
}

// parsePromptFromText tenta extrair prompt de texto não estruturado
func (c *ClaudeStep) parsePromptFromText(text string) VideoPrompt {
	// Parser de fallback para textos não estruturados
	return VideoPrompt{
		Scene:      extractField(text, "scene:", "cena:"),
		Camera:     extractField(text, "camera:", "câmera:"),
		Action:     extractField(text, "action:", "ação:"),
		Style:      extractField(text, "style:", "estilo:"),
		Duration:   30, // Duração padrão
		Quality:    "high",
		FPS:        30,
		Resolution: "1920x1080",
	}
}

// ========================================
// CLIENTE GEMINI 2.5 PRO
// ========================================

// GeminiStep implementa o step para Gemini
type GeminiStep struct {
	BaseStep
}

// NewGeminiStep cria um novo step Gemini
func NewGeminiStep(config ModelConfig) *GeminiStep {
	return &GeminiStep{
		BaseStep: BaseStep{
			Name:       "Gemini 2.5 Pro",
			Type:       "text",
			Config:     config,
			HTTPClient: &http.Client{Timeout: time.Duration(config.Timeout) * time.Second},
		},
	}
}

// Process processa input com Gemini
func (g *GeminiStep) Process(ctx context.Context, input interface{}, config ModelConfig) (interface{}, error) {
	if config.Name != "" {
		g.Config = config
	}
	
	switch v := input.(type) {
	case []VideoPrompt:
		return g.enhancePrompts(ctx, v)
	case string:
		if g.Config.ResearchMode {
			return g.deepResearch(ctx, v)
		}
		return g.processText(ctx, v)
	case map[string]interface{}:
		return g.processStructured(ctx, v)
	default:
		return nil, fmt.Errorf("tipo de input não suportado para Gemini: %T", input)
	}
}

// enhancePrompts aprimora prompts com Gemini
func (g *GeminiStep) enhancePrompts(ctx context.Context, prompts []VideoPrompt) ([]VideoPrompt, error) {
	enhancedPrompts := make([]VideoPrompt, len(prompts))
	
	for i, prompt := range prompts {
		log.Printf("[Gemini] Aprimorando prompt %d/%d", i+1, len(prompts))
		
		// Construir requisição de aprimoramento
		enhancementPrompt := fmt.Sprintf(`
Aprimore este prompt de vídeo adicionando:
- Detalhes visuais ultra-realistas
- Descrições precisas de iluminação (golden hour, neon, etc)
- Composição cinematográfica (rule of thirds, depth of field)
- Atmosfera e mood específicos
- Paleta de cores
- Referências de estilo (diretores, filmes)

Prompt original:
%+v

Retorne um JSON com os mesmos campos, mas aprimorados.
`, prompt)
		
		payload := map[string]interface{}{
			"contents": []map[string]interface{}{
				{
					"parts": []map[string]string{
						{"text": enhancementPrompt},
					},
				},
			},
			"generationConfig": map[string]interface{}{
				"temperature":     g.Config.Temperature,
				"maxOutputTokens": g.Config.MaxTokens,
				"topP":           g.Config.TopP,
			},
			"safetySettings": []map[string]string{
				{"category": "HARM_CATEGORY_DANGEROUS_CONTENT", "threshold": "BLOCK_NONE"},
			},
		}
		
		jsonData, _ := json.Marshal(payload)
		url := fmt.Sprintf("%s/models/%s:generateContent?key=%s", 
			g.Config.BaseURL, g.Config.Model, g.Config.APIKey)
		
		req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
		if err != nil {
			return nil, fmt.Errorf("erro ao criar requisição Gemini: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		
		resp, err := g.HTTPClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("erro na requisição Gemini: %w", err)
		}
		defer resp.Body.Close()
		
		var result map[string]interface{}
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
			return nil, fmt.Errorf("erro ao decodificar resposta Gemini: %w", err)
		}
		
		// Extrair e parsear resposta
		enhanced := g.parseGeminiResponse(result, prompt)
		enhanced.Metadata["enhanced_by"] = "Gemini"
		enhanced.Metadata["enhancement_level"] = "ultra"
		
		enhancedPrompts[i] = enhanced
	}
	
	log.Printf("[Gemini] %d prompts aprimorados com sucesso", len(enhancedPrompts))
	
	return enhancedPrompts, nil
}

// deepResearch executa pesquisa profunda com Gemini
func (g *GeminiStep) deepResearch(ctx context.Context, topic string) (map[string]interface{}, error) {
	log.Printf("[Gemini] Executando pesquisa profunda sobre: %s", topic)
	
	researchPrompt := fmt.Sprintf(`
Execute uma pesquisa profunda e abrangente sobre: %s

Inclua:
1. Contexto histórico e evolução
2. Estado atual e tendências
3. Principais players e stakeholders
4. Tecnologias e metodologias relevantes
5. Desafios e oportunidades
6. Projeções futuras
7. Casos de uso e exemplos práticos
8. Métricas e estatísticas importantes
9. Recursos e referências adicionais
10. Insights e conclusões

Formate a resposta como um relatório estruturado em Markdown.
`, topic)
	
	payload := map[string]interface{}{
		"contents": []map[string]interface{}{
			{
				"parts": []map[string]string{
					{"text": researchPrompt},
				},
			},
		},
		"generationConfig": map[string]interface{}{
			"temperature":     0.3, // Temperatura baixa para pesquisa factual
			"maxOutputTokens": 8000, // Máximo de tokens para pesquisa profunda
			"topP":           0.9,
		},
	}
	
	jsonData, _ := json.Marshal(payload)
	url := fmt.Sprintf("%s/models/%s:generateContent?key=%s", 
		g.Config.BaseURL, g.Config.Model, g.Config.APIKey)
	
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	
	resp, err := g.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	
	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	
	// Extrair conteúdo da pesquisa
	candidates := result["candidates"].([]interface{})
	content := candidates[0].(map[string]interface{})["content"].(map[string]interface{})
	parts := content["parts"].([]interface{})
	researchText := parts[0].(map[string]interface{})["text"].(string)
	
	// Estruturar resultado da pesquisa
	research := map[string]interface{}{
		"topic":      topic,
		"content":    researchText,
		"timestamp":  time.Now().Unix(),
		"model":      g.Config.Model,
		"tokens":     len(researchText) / 4, // Estimativa
		"quality":    "deep",
	}
	
	log.Printf("[Gemini] Pesquisa concluída: %d caracteres gerados", len(researchText))
	
	return research, nil
}

// processText processa texto simples
func (g *GeminiStep) processText(ctx context.Context, text string) (string, error) {
	payload := map[string]interface{}{
		"contents": []map[string]interface{}{
			{
				"parts": []map[string]string{
					{"text": g.Config.SystemPrompt + "\n\n" + text},
				},
			},
		},
		"generationConfig": map[string]interface{}{
			"temperature":     g.Config.Temperature,
			"maxOutputTokens": g.Config.MaxTokens,
		},
	}
	
	jsonData, _ := json.Marshal(payload)
	url := fmt.Sprintf("%s/models/%s:generateContent?key=%s", 
		g.Config.BaseURL, g.Config.Model, g.Config.APIKey)
	
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	
	resp, err := g.HTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	
	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	
	candidates := result["candidates"].([]interface{})
	content := candidates[0].(map[string]interface{})["content"].(map[string]interface{})
	parts := content["parts"].([]interface{})
	responseText := parts[0].(map[string]interface{})["text"].(string)
	
	return responseText, nil
}

// processStructured processa input estruturado
func (g *GeminiStep) processStructured(ctx context.Context, data map[string]interface{}) (interface{}, error) {
	// Processar diferentes tipos de requisições estruturadas
	if action, ok := data["action"].(string); ok {
		switch action {
		case "research":
			topic := data["topic"].(string)
			return g.deepResearch(ctx, topic)
		case "enhance":
			prompts := data["prompts"].([]VideoPrompt)
			return g.enhancePrompts(ctx, prompts)
		case "generate":
			text := data["text"].(string)
			return g.processText(ctx, text)
		default:
			return nil, fmt.Errorf("ação não reconhecida: %s", action)
		}
	}
	
	return nil, fmt.Errorf("estrutura de dados inválida")
}

// parseGeminiResponse parseia resposta do Gemini
func (g *GeminiStep) parseGeminiResponse(result map[string]interface{}, original VideoPrompt) VideoPrompt {
	// Tentar extrair JSON da resposta
	candidates, ok := result["candidates"].([]interface{})
	if !ok || len(candidates) == 0 {
		return original
	}
	
	content := candidates[0].(map[string]interface{})["content"].(map[string]interface{})
	parts := content["parts"].([]interface{})
	if len(parts) == 0 {
		return original
	}
	
	text := parts[0].(map[string]interface{})["text"].(string)
	
	// Tentar parsear como JSON
	var enhanced VideoPrompt
	if err := json.Unmarshal([]byte(text), &enhanced); err != nil {
		// Se falhar, manter original com alguns aprimoramentos
		enhanced = original
		enhanced.Style = "cinematic, ultra-detailed, " + original.Style
		enhanced.Lighting = "volumetric lighting, ray tracing"
		enhanced.Mood = "immersive, atmospheric"
	}
	
	// Preservar metadados originais
	if enhanced.Metadata == nil {
		enhanced.Metadata = make(map[string]interface{})
	}
	for k, v := range original.Metadata {
		enhanced.Metadata[k] = v
	}
	
	return enhanced
}

// ========================================
// CLIENTE VEO3 (GERAÇÃO DE VÍDEO)
// ========================================

// Veo3Step implementa o step para Veo3
type Veo3Step struct {
	BaseStep
}

// NewVeo3Step cria um novo step Veo3
func NewVeo3Step(config ModelConfig) *Veo3Step {
	return &Veo3Step{
		BaseStep: BaseStep{
			Name:       "Veo3",
			Type:       "video",
			Config:     config,
			HTTPClient: &http.Client{Timeout: time.Duration(config.Timeout) * time.Second},
		},
	}
}

// Process processa prompts para gerar vídeos
func (v *Veo3Step) Process(ctx context.Context, input interface{}, config ModelConfig) (interface{}, error) {
	if config.Name != "" {
		v.Config = config
	}
	
	switch prompts := input.(type) {
	case []VideoPrompt:
		return v.generateVideos(ctx, prompts)
	case VideoPrompt:
		url, err := v.generateSingleVideo(ctx, prompts)
		return []string{url}, err
	default:
		return nil, fmt.Errorf("Veo3 espera []VideoPrompt ou VideoPrompt, recebeu %T", input)
	}
}

// generateVideos gera vídeos para múltiplos prompts
func (v *Veo3Step) generateVideos(ctx context.Context, prompts []VideoPrompt) ([]string, error) {
	var videoURLs []string
	
	for i, prompt := range prompts {
		log.Printf("[Veo3] Gerando vídeo %d/%d", i+1, len(prompts))
		
		url, err := v.generateSingleVideo(ctx, prompt)
		if err != nil {
			log.Printf("[Veo3] Erro ao gerar vídeo %d: %v", i+1, err)
			// Continuar com próximo vídeo em vez de falhar tudo
			videoURLs = append(videoURLs, "")
			continue
		}
		
		videoURLs = append(videoURLs, url)
		
		// Delay entre gerações para não sobrecarregar API
		if i < len(prompts)-1 {
			time.Sleep(2 * time.Second)
		}
	}
	
	log.Printf("[Veo3] Gerados %d vídeos com sucesso", len(videoURLs))
	
	return videoURLs, nil
}

// generateSingleVideo gera um único vídeo
func (v *Veo3Step) generateSingleVideo(ctx context.Context, prompt VideoPrompt) (string, error) {
	// Construir prompt completo combinando todos os campos
	fullPrompt := fmt.Sprintf("%s. %s. Style: %s. Camera: %s. Lighting: %s. Mood: %s",
		prompt.Scene, prompt.Action, prompt.Style, prompt.Camera, 
		prompt.Lighting, prompt.Mood)
	
	// Payload para geração de vídeo
	payload := map[string]interface{}{
		"prompt":     fullPrompt,
		"duration":   prompt.Duration,
		"fps":        prompt.FPS,
		"resolution": prompt.Resolution,
		"quality":    prompt.Quality,
		"style":      prompt.Style,
		"parameters": v.Config.Parameters, // Parâmetros adicionais do config
	}
	
	// Adicionar parâmetros específicos do Veo3
	if params, ok := v.Config.Parameters["veo3"].(map[string]interface{}); ok {
		for k, v := range params {
			payload[k] = v
		}
	}
	
	jsonData, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, "POST", v.Config.BaseURL+"/generate", bytes.NewBuffer(jsonData))
	if err != nil {
		return "", fmt.Errorf("erro ao criar requisição Veo3: %w", err)
	}
	
	req.Header.Set("Authorization", "Bearer "+v.Config.APIKey)
	req.Header.Set("Content-Type", "application/json")
	
	resp, err := v.HTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("erro na requisição Veo3: %w", err)
	}
	defer resp.Body.Close()
	
	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("erro ao decodificar resposta Veo3: %w", err)
	}
	
	// Obter ID da geração
	generationID, ok := result["id"].(string)
	if !ok {
		return "", fmt.Errorf("ID de geração não encontrado na resposta")
	}
	
	log.Printf("[Veo3] Geração iniciada com ID: %s", generationID)
	
	// Aguardar conclusão da geração
	videoURL, err := v.waitForVideo(ctx, generationID)
	if err != nil {
		return "", fmt.Errorf("erro ao aguardar vídeo: %w", err)
	}
	
	log.Printf("[Veo3] Vídeo gerado com sucesso: %s", videoURL)
	
	return videoURL, nil
}

// waitForVideo aguarda a conclusão da geração do vídeo
func (v *Veo3Step) waitForVideo(ctx context.Context, generationID string) (string, error) {
	// Configurar polling
	maxAttempts := 60 // 10 minutos máximo
	pollInterval := 10 * time.Second
	
	for attempt := 0; attempt < maxAttempts; attempt++ {
		// Verificar status
		status, url, err := v.checkVideoStatus(ctx, generationID)
		if err != nil {
			return "", fmt.Errorf("erro ao verificar status: %w", err)
		}
		
		switch status {
		case "completed", "success":
			return url, nil
		case "failed", "error":
			return "", fmt.Errorf("geração de vídeo falhou")
		case "processing", "pending", "queued":
			log.Printf("[Veo3] Status: %s - Aguardando... (%d/%d)", status, attempt+1, maxAttempts)
			
			// Aguardar antes de próxima verificação
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(pollInterval):
				continue
			}
		default:
			log.Printf("[Veo3] Status desconhecido: %s", status)
		}
	}
	
	return "", fmt.Errorf("timeout aguardando geração do vídeo")
}

// checkVideoStatus verifica o status da geração
func (v *Veo3Step) checkVideoStatus(ctx context.Context, generationID string) (string, string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", 
		v.Config.BaseURL+"/status/"+generationID, nil)
	if err != nil {
		return "", "", err
	}
	
	req.Header.Set("Authorization", "Bearer "+v.Config.APIKey)
	
	resp, err := v.HTTPClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	
	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", "", err
	}
	
	status, _ := result["status"].(string)
	url, _ := result["video_url"].(string)
	
	// Alguns serviços podem usar campos diferentes
	if url == "" {
		url, _ = result["url"].(string)
	}
	if url == "" {
		url, _ = result["download_url"].(string)
	}
	
	return status, url, nil
}

// ========================================
// CLIENTE CLING (EDITOR DE VÍDEO)
// ========================================

// ClingStep implementa o step para Cling
type ClingStep struct {
	BaseStep
}

// NewClingStep cria um novo step Cling
func NewClingStep(config ModelConfig) *ClingStep {
	return &ClingStep{
		BaseStep: BaseStep{
			Name:       "Cling",
			Type:       "editor",
			Config:     config,
			HTTPClient: &http.Client{Timeout: time.Duration(config.Timeout) * time.Second},
		},
	}
}

// Process processa vídeos para edição
func (c *ClingStep) Process(ctx context.Context, input interface{}, config ModelConfig) (interface{}, error) {
	if config.Name != "" {
		c.Config = config
	}
	
	videoURLs, ok := input.([]string)
	if !ok {
		return nil, fmt.Errorf("Cling espera []string (URLs de vídeo), recebeu %T", input)
	}
	
	return c.editVideos(ctx, videoURLs)
}

// editVideos edita e combina múltiplos vídeos
func (c *ClingStep) editVideos(ctx context.Context, videoURLs []string) (string, error) {
	log.Printf("[Cling] Editando %d vídeos", len(videoURLs))
	
	// Filtrar URLs vazias
	var validURLs []string
	for _, url := range videoURLs {
		if url != "" {
			validURLs = append(validURLs, url)
		}
	}
	
	if len(validURLs) == 0 {
		return "", fmt.Errorf("nenhum vídeo válido para editar")
	}
	
	// Configurar edição
	editConfig := map[string]interface{}{
		"videos": validURLs,
		"transitions": c.Config.Parameters["transitions"],
		"effects": map[string]interface{}{
			"color_correction": true,
			"stabilization":    true,
			"audio_sync":       true,
			"noise_reduction":  true,
			"upscaling":        c.Config.Parameters["upscaling"],
		},
		"output": map[string]interface{}{
			"format":     c.Config.Parameters["output_format"],
			"resolution": c.Config.Parameters["resolution"],
			"fps":        c.Config.Parameters["fps"],
			"bitrate":    c.Config.Parameters["bitrate"],
			"codec":      c.Config.Parameters["codec"],
		},
		"audio": map[string]interface{}{
			"background_music": c.Config.Parameters["background_music"],
			"volume_levels":    c.Config.Parameters["volume_levels"],
			"crossfade":        true,
		},
		"branding": map[string]interface{}{
			"watermark": c.Config.Parameters["watermark"],
			"intro":     c.Config.Parameters["intro"],
			"outro":     c.Config.Parameters["outro"],
		},
	}
	
	jsonData, _ := json.Marshal(editConfig)
	req, err := http.NewRequestWithContext(ctx, "POST", c.Config.BaseURL+"/edit", bytes.NewBuffer(jsonData))
	if err != nil {
		return "", fmt.Errorf("erro ao criar requisição Cling: %w", err)
	}
	
	req.Header.Set("Authorization", "Bearer "+c.Config.APIKey)
	req.Header.Set("Content-Type", "application/json")
	
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("erro na requisição Cling: %w", err)
	}
	defer resp.Body.Close()
	
	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("erro ao decodificar resposta Cling: %w", err)
	}
	
	editID, ok := result["edit_id"].(string)
	if !ok {
		return "", fmt.Errorf("ID de edição não encontrado")
	}
	
	log.Printf("[Cling] Edição iniciada com ID: %s", editID)
	
	// Aguardar conclusão da edição
	finalVideoURL, err := c.waitForEdit(ctx, editID)
	if err != nil {
		return "", fmt.Errorf("erro ao aguardar edição: %w", err)
	}
	
	log.Printf("[Cling] Edição concluída: %s", finalVideoURL)
	
	return finalVideoURL, nil
}

// waitForEdit aguarda a conclusão da edição
func (c *ClingStep) waitForEdit(ctx context.Context, editID string) (string, error) {
	maxAttempts := 120 // 30 minutos máximo
	pollInterval := 15 * time.Second
	
	for attempt := 0; attempt < maxAttempts; attempt++ {
		status, url, err := c.checkEditStatus(ctx, editID)
		if err != nil {
			return "", err
		}
		
		switch status {
		case "completed":
			return url, nil
		case "failed":
			return "", fmt.Errorf("edição falhou")
		case "processing":
			progress, _ := c.getEditProgress(ctx, editID)
			log.Printf("[Cling] Processando... %d%% (%d/%d)", progress, attempt+1, maxAttempts)
			
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(pollInterval):
				continue
			}
		}
	}
	
	return "", fmt.Errorf("timeout aguardando edição")
}

// checkEditStatus verifica o status da edição
func (c *ClingStep) checkEditStatus(ctx context.Context, editID string) (string, string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", 
		c.Config.BaseURL+"/status/"+editID, nil)
	if err != nil {
		return "", "", err
	}
	
	req.Header.Set("Authorization", "Bearer "+c.Config.APIKey)
	
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	
	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", "", err
	}
	
	status := result["status"].(string)
	url, _ := result["video_url"].(string)
	
	return status, url, nil
}

// getEditProgress obtém o progresso da edição
func (c *ClingStep) getEditProgress(ctx context.Context, editID string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", 
		c.Config.BaseURL+"/progress/"+editID, nil)
	if err != nil {
		return 0, err
	}
	
	req.Header.Set("Authorization", "Bearer "+c.Config.APIKey)
	
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	
	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return 0, err
	}
	
	progress, _ := result["progress"].(float64)
	
	return int(progress), nil
}

// ========================================
// SISTEMA DE COMPOSIÇÃO DE PIPELINE
// ========================================

// PipelineBuilder constrói pipelines customizados
type PipelineBuilder struct {
	steps   []PipelineStep
	config  *PipelineConfig
	context context.Context
}

// NewPipelineBuilder cria um novo builder
func NewPipelineBuilder(config *PipelineConfig) *PipelineBuilder {
	return &PipelineBuilder{
		steps:   []PipelineStep{},
		config:  config,
		context: context.Background(),
	}
}

// WithContext define o contexto
func (pb *PipelineBuilder) WithContext(ctx context.Context) *PipelineBuilder {
	pb.context = ctx
	return pb
}

// AddStep adiciona um step ao pipeline
func (pb *PipelineBuilder) AddStep(stepName string, customConfig ...ModelConfig) *PipelineBuilder {
	// Obter configuração do modelo
	config, exists := pb.config.Models[stepName]
	if !exists {
		log.Printf("Aviso: configuração não encontrada para %s, usando padrão", stepName)
		config = ModelConfig{
			Name:        stepName,
			Temperature: 0.7,
			MaxTokens:   2000,
			Timeout:     60,
		}
	}
	
	// Aplicar configuração customizada se fornecida
	if len(customConfig) > 0 {
		config = mergeConfigs(config, customConfig[0])
	}
	
	// Criar step apropriado
	var step PipelineStep
	switch stepName {
	case "gpt", "gpt-5", "openai":
		step = NewGPTStep(config)
	case "claude", "claude-opus":
		step = NewClaudeStep(config)
	case "gemini", "gemini-pro":
		step = NewGeminiStep(config)
	case "veo3", "veo":
		step = NewVeo3Step(config)
	case "cling", "editor":
		step = NewClingStep(config)
	default:
		log.Printf("Tipo de step não reconhecido: %s", stepName)
		return pb
	}
	
	pb.steps = append(pb.steps, step)
	log.Printf("Step adicionado: %s (tipo: %s)", step.GetName(), step.GetType())
	
	return pb
}

// AddCustomStep adiciona um step customizado
func (pb *PipelineBuilder) AddCustomStep(step PipelineStep) *PipelineBuilder {
	pb.steps = append(pb.steps, step)
	return pb
}

// Build constrói o pipeline final
func (pb *PipelineBuilder) Build() *Pipeline {
	return &Pipeline{
		steps:   pb.steps,
		config:  pb.config,
		context: pb.context,
	}
}

// Pipeline representa um pipeline executável
type Pipeline struct {
	steps   []PipelineStep
	config  *PipelineConfig
	context context.Context
	project *VideoProject
}

// Execute executa o pipeline completo
func (p *Pipeline) Execute(initialInput interface{}) (*VideoProject, error) {
	// Inicializar projeto
	p.project = &VideoProject{
		ID:        generateID(),
		Name:      fmt.Sprintf("Pipeline_%s", time.Now().Format("20060102_150405")),
		Status:    "iniciado",
		Pipeline:  p.describePipeline(),
		Metadata:  make(map[string]string),
		CreatedAt: time.Now(),
	}
	
	log.Printf("========================================")
	log.Printf("Iniciando Pipeline: %s", p.project.Name)
	log.Printf("Steps: %s", p.project.Pipeline)
	log.Printf("========================================")
	
	// Executar cada step em sequência
	currentOutput := initialInput
	var err error
	
	for i, step := range p.steps {
		log.Printf("\n--- Executando Step %d/%d: %s ---", i+1, len(p.steps), step.GetName())
		
		// Validar input
		if err := step.Validate(currentOutput); err != nil {
			return nil, fmt.Errorf("validação falhou no step %s: %w", step.GetName(), err)
		}
		
		// Processar
		startTime := time.Now()
		currentOutput, err = step.Process(p.context, currentOutput, step.GetConfig())
		if err != nil {
			p.project.Status = "erro"
			return p.project, fmt.Errorf("erro no step %s: %w", step.GetName(), err)
		}
		
		duration := time.Since(startTime)
		log.Printf("Step %s concluído em %v", step.GetName(), duration)
		
		// Atualizar projeto com resultados
		p.updateProject(step, currentOutput)
	}
	
	// Finalizar projeto
	now := time.Now()
	p.project.CompletedAt = &now
	p.project.Status = "completo"
	
	// Se o output final for uma URL de vídeo, adicionar ao projeto
	if videoURL, ok := currentOutput.(string); ok {
		p.project.FinalVideo = videoURL
	}
	
	log.Printf("\n========================================")
	log.Printf("Pipeline Concluído com Sucesso!")
	log.Printf("Projeto: %s", p.project.ID)
	log.Printf("Duração total: %v", p.project.CompletedAt.Sub(p.project.CreatedAt))
	log.Printf("========================================\n")
	
	return p.project, nil
}

// describePipeline cria descrição textual do pipeline
func (p *Pipeline) describePipeline() string {
	var steps []string
	for _, step := range p.steps {
		steps = append(steps, step.GetName())
	}
	return fmt.Sprintf("%s", strings.Join(steps, " → "))
}

// updateProject atualiza o projeto com resultados do step
func (p *Pipeline) updateProject(step PipelineStep, output interface{}) {
	stepType := step.GetType()
	
	switch stepType {
	case "text":
		// Processar output de texto
		switch v := output.(type) {
		case []string:
			// Takes/scripts
			for i, text := range v {
				take := Take{
					Number:      i + 1,
					Script:      text,
					Status:      "processado",
					ProcessedBy: []string{step.GetName()},
				}
				p.project.Takes = append(p.project.Takes, take)
			}
		case []VideoPrompt:
			// Prompts estruturados
			for i, prompt := range v {
				if i < len(p.project.Takes) {
					p.project.Takes[i].Prompts = append(p.project.Takes[i].Prompts, prompt)
					p.project.Takes[i].ProcessedBy = append(p.project.Takes[i].ProcessedBy, step.GetName())
				}
			}
		}
		
	case "video":
		// URLs de vídeo
		if urls, ok := output.([]string); ok {
			for i, url := range urls {
				if i < len(p.project.Takes) {
					p.project.Takes[i].VideoURLs = append(p.project.Takes[i].VideoURLs, url)
					p.project.Takes[i].Status = "vídeo_gerado"
				}
			}
		}
		
	case "editor":
		// Vídeo final editado
		if url, ok := output.(string); ok {
			p.project.FinalVideo = url
		}
	}
	
	// Adicionar metadados
	p.project.Metadata[fmt.Sprintf("step_%s", step.GetName())] = time.Now().Format(time.RFC3339)
}

// ========================================
// FUNÇÕES AUXILIARES
// ========================================

// extractField extrai campo de texto não estruturado
func extractField(text string, markers ...string) string {
	lowerText := strings.ToLower(text)
	for _, marker := range markers {
		markerLower := strings.ToLower(marker)
		if idx := strings.Index(lowerText, markerLower); idx != -1 {
			// Extrair texto após o marcador até próxima linha ou fim
			startIdx := idx + len(markerLower)
			endIdx := strings.Index(lowerText[startIdx:], "\n")
			if endIdx == -1 {
				return strings.TrimSpace(text[startIdx:])
			}
			return strings.TrimSpace(text[startIdx : startIdx+endIdx])
		}
	}
	return ""
}

// generateID gera um ID único para o projeto
func generateID() string {
	// Combinar timestamp com valor aleatório para garantir unicidade
	rand.Seed(time.Now().UnixNano())
	return fmt.Sprintf("%d_%06d", time.Now().Unix(), rand.Intn(1000000))
}

// mergeConfigs mescla duas configurações de modelo
func mergeConfigs(base, override ModelConfig) ModelConfig {
	result := base
	
	// Sobrescrever campos não-zero do override
	if override.Name != "" {
		result.Name = override.Name
	}
	if override.Model != "" {
		result.Model = override.Model
	}
	if override.APIKey != "" {
		result.APIKey = override.APIKey
	}
	if override.BaseURL != "" {
		result.BaseURL = override.BaseURL
	}
	if override.SystemPrompt != "" {
		result.SystemPrompt = override.SystemPrompt
	}
	if override.Temperature > 0 {
		result.Temperature = override.Temperature
	}
	if override.MaxTokens > 0 {
		result.MaxTokens = override.MaxTokens
	}
	if override.Timeout > 0 {
		result.Timeout = override.Timeout
	}
	if override.RetryAttempts > 0 {
		result.RetryAttempts = override.RetryAttempts
	}
	
	// Mesclar parâmetros
	if override.Parameters != nil {
		if result.Parameters == nil {
			result.Parameters = make(map[string]interface{})
		}
		for k, v := range override.Parameters {
			result.Parameters[k] = v
		}
	}
	
	// Mesclar configuração de pesquisa
	if override.ResearchMode {
		result.ResearchMode = true
		result.ResearchConfig = override.ResearchConfig
	}
	
	return result
}

// ========================================
// GOOGLE DRIVE UPLOAD
// ========================================

// DriveUploader gerencia uploads para o Google Drive
type DriveUploader struct {
	service *drive.Service
}

// NewDriveUploader cria um novo uploader do Drive
func NewDriveUploader(credentialsPath string) (*DriveUploader, error) {
	ctx := context.Background()
	
	// Ler arquivo de credenciais
	b, err := os.ReadFile(credentialsPath)
	if err != nil {
		return nil, fmt.Errorf("erro ao ler credenciais: %v", err)
	}
	
	// Configurar OAuth2
	config, err := google.ConfigFromJSON(b, drive.DriveFileScope)
	if err != nil {
		return nil, fmt.Errorf("erro ao parsear credenciais: %v", err)
	}
	
	// Obter cliente autenticado
	client := getOAuthClient(config)
	
	// Criar serviço do Drive
	srv, err := drive.NewService(ctx, option.WithHTTPClient(client))
	if err != nil {
		return nil, fmt.Errorf("erro ao criar serviço do Drive: %v", err)
	}
	
	return &DriveUploader{service: srv}, nil
}

// UploadVideo faz upload de um vídeo para o Drive
func (d *DriveUploader) UploadVideo(videoURL, fileName, folderID string) (*drive.File, error) {
	log.Printf("[Drive] Baixando vídeo de: %s", videoURL)
	
	// Download do vídeo
	resp, err := http.Get(videoURL)
	if err != nil {
		return nil, fmt.Errorf("erro ao baixar vídeo: %v", err)
	}
	defer resp.Body.Close()
	
	// Criar arquivo temporário
	tmpFile, err := os.CreateTemp("", "video-*.mp4")
	if err != nil {
		return nil, fmt.Errorf("erro ao criar arquivo temporário: %v", err)
	}
	defer os.Remove(tmpFile.Name())
	defer tmpFile.Close()
	
	// Copiar vídeo para arquivo temporário
	written, err := io.Copy(tmpFile, resp.Body)
	if err != nil {
		return nil, fmt.Errorf("erro ao salvar vídeo: %v", err)
	}
	
	log.Printf("[Drive] Vídeo baixado: %.2f MB", float64(written)/(1024*1024))
	
	// Resetar ponteiro do arquivo
	tmpFile.Seek(0, 0)
	
	// Preparar metadados do arquivo
	file := &drive.File{
		Name:     fileName,
		MimeType: "video/mp4",
		Description: fmt.Sprintf("Vídeo gerado pelo pipeline em %s", 
			time.Now().Format("02/01/2006 15:04")),
	}
	
	// Adicionar à pasta específica se fornecida
	if folderID != "" {
		file.Parents = []string{folderID}
	}
	
	log.Printf("[Drive] Fazendo upload: %s", fileName)
	
	// Fazer upload para o Drive
	driveFile, err := d.service.Files.Create(file).
		Media(tmpFile).
		ProgressUpdater(func(now, size int64) {
			percent := float64(now) / float64(size) * 100
			log.Printf("[Drive] Upload: %.1f%%", percent)
		}).
		Do()
	
	if err != nil {
		return nil, fmt.Errorf("erro no upload para Drive: %v", err)
	}
	
	log.Printf("[Drive] Upload concluído! ID: %s", driveFile.Id)
	
	// Gerar link compartilhável
	d.createShareableLink(driveFile.Id)
	
	return driveFile, nil
}

// createShareableLink cria um link compartilhável para o arquivo
func (d *DriveUploader) createShareableLink(fileID string) {
	permission := &drive.Permission{
		Type: "anyone",
		Role: "reader",
	}
	
	_, err := d.service.Permissions.Create(fileID, permission).Do()
	if err != nil {
		log.Printf("[Drive] Aviso: não foi possível criar link compartilhável: %v", err)
	} else {
		shareLink := fmt.Sprintf("https://drive.google.com/file/d/%s/view", fileID)
		log.Printf("[Drive] Link compartilhável: %s", shareLink)
	}
}

// getOAuthClient obtém cliente OAuth autenticado
func getOAuthClient(config *oauth2.Config) *http.Client {
	tokenFile := "token.json"
	tok, err := tokenFromFile(tokenFile)
	if err != nil {
		tok = getTokenFromWeb(config)
		saveToken(tokenFile, tok)
	}
	return config.Client(context.Background(), tok)
}

// getTokenFromWeb obtém token através do navegador
func getTokenFromWeb(config *oauth2.Config) *oauth2.Token {
	authURL := config.AuthCodeURL("state-token", oauth2.AccessTypeOffline)
	fmt.Printf("Acesse este link no seu navegador e digite o código de autorização: \n%v\n", authURL)
	
	var authCode string
	if _, err := fmt.Scan(&authCode); err != nil {
		log.Fatalf("Erro ao ler código de autorização: %v", err)
	}
	
	tok, err := config.Exchange(context.TODO(), authCode)
	if err != nil {
		log.Fatalf("Erro ao obter token: %v", err)
	}
	return tok
}

// tokenFromFile lê token do arquivo
func tokenFromFile(file string) (*oauth2.Token, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	tok := &oauth2.Token{}
	err = json.NewDecoder(f).Decode(tok)
	return tok, err
}

// saveToken salva token em arquivo
func saveToken(path string, token *oauth2.Token) {
	fmt.Printf("Salvando token em: %s\n", path)
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		log.Fatalf("Erro ao salvar token: %v", err)
	}
	defer f.Close()
	json.NewEncoder(f).Encode(token)
}

// ========================================
// CARREGAMENTO DE CONFIGURAÇÃO
// ========================================

// LoadConfig carrega configuração de arquivo YAML
func LoadConfig(configPath string) (*PipelineConfig, error) {
	// Ler arquivo
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("erro ao ler arquivo de configuração: %v", err)
	}
	
	// Parsear YAML
	var config PipelineConfig
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("erro ao parsear configuração: %v", err)
	}
	
	// Carregar variáveis de ambiente para API keys
	loadEnvVars(&config)
	
	// Validar configuração
	if err := validateConfig(&config); err != nil {
		return nil, fmt.Errorf("configuração inválida: %v", err)
	}
	
	log.Printf("Configuração carregada: %d modelos configurados", len(config.Models))
	
	return &config, nil
}

// loadEnvVars carrega variáveis de ambiente
func loadEnvVars(config *PipelineConfig) {
	// Substituir placeholders por valores do ambiente
	for name, model := range config.Models {
		if model.APIKey == "" || strings.HasPrefix(model.APIKey, "${") {
			envVar := fmt.Sprintf("%s_API_KEY", strings.ToUpper(name))
			if value := os.Getenv(envVar); value != "" {
				model.APIKey = value
				config.Models[name] = model
			}
		}
	}
	
	// Drive folder ID
	if config.DriveFolderID == "" {
		config.DriveFolderID = os.Getenv("DRIVE_FOLDER_ID")
	}
}

// validateConfig valida a configuração
func validateConfig(config *PipelineConfig) error {
	// Verificar se há pelo menos um modelo configurado
	if len(config.Models) == 0 {
		return fmt.Errorf("nenhum modelo configurado")
	}
	
	// Verificar configurações essenciais de cada modelo
	for name, model := range config.Models {
		if model.APIKey == "" {
			log.Printf("Aviso: API key não configurada para %s", name)
		}
		if model.BaseURL == "" {
			log.Printf("Aviso: Base URL não configurada para %s", name)
		}
		
		// Definir valores padrão se necessário
		if model.Timeout == 0 {
			model.Timeout = 60
		}
		if model.RetryAttempts == 0 {
			model.RetryAttempts = 3
		}
		if model.Temperature == 0 {
			model.Temperature = 0.7
		}
		if model.MaxTokens == 0 {
			model.MaxTokens = 2000
		}
		
		config.Models[name] = model
	}
	
	return nil
}

// ========================================
// EXEMPLOS DE USO E WORKFLOWS
// ========================================

// CreateBasicPipeline cria um pipeline básico GPT → Claude → Veo3 → Cling
func CreateBasicPipeline(config *PipelineConfig) *Pipeline {
	return NewPipelineBuilder(config).
		AddStep("gpt").
		AddStep("claude").
		AddStep("veo3").
		AddStep("cling").
		Build()
}

// CreateResearchPipeline cria pipeline com pesquisa profunda
func CreateResearchPipeline(config *PipelineConfig) *Pipeline {
	// Configurar Gemini para modo pesquisa
	geminiResearch := config.Models["gemini"]
	geminiResearch.ResearchMode = true
	geminiResearch.ResearchConfig = ResearchConfig{
		Enabled:      true,
		MaxResults:   10,
		DeepAnalysis: true,
	}
	
	return NewPipelineBuilder(config).
		AddStep("gemini", geminiResearch).  // Pesquisa profunda
		AddStep("gpt").                      // Gerar roteiro baseado na pesquisa
		AddStep("claude").                   // Converter em prompts
		AddStep("gemini").                   // Aprimorar prompts
		AddStep("veo3").                     // Gerar vídeos
		AddStep("cling").                    // Editar
		Build()
}

// CreateCustomPipeline cria pipeline customizado com configurações específicas
func CreateCustomPipeline(config *PipelineConfig, steps []string) *Pipeline {
	builder := NewPipelineBuilder(config)
	
	for _, step := range steps {
		// Parsear step com parâmetros (ex: "gemini:research=true")
		parts := strings.Split(step, ":")
		stepName := parts[0]
		
		// Configuração customizada se houver parâmetros
		if len(parts) > 1 {
			customConfig := config.Models[stepName]
			// Parsear parâmetros adicionais
			for _, param := range strings.Split(parts[1], ",") {
				kv := strings.Split(param, "=")
				if len(kv) == 2 {
					switch kv[0] {
					case "research":
						customConfig.ResearchMode = kv[1] == "true"
					case "temperature":
						if temp, err := strconv.ParseFloat(kv[1], 32); err == nil {
							customConfig.Temperature = float32(temp)
						}
					case "max_tokens":
						if tokens, err := strconv.Atoi(kv[1]); err == nil {
							customConfig.MaxTokens = tokens
						}
					}
				}
			}
			builder.AddStep(stepName, customConfig)
		} else {
			builder.AddStep(stepName)
		}
	}
	
	return builder.Build()
}

// ========================================
// FUNÇÃO PRINCIPAL
// ========================================

func main() {
	log.SetFlags(log.Ldate | log.Ltime | log.Lshortfile)
	log.Println("========================================")
	log.Println("    PIPELINE DE GERAÇÃO DE VÍDEOS")
	log.Println("========================================")
	
	// Carregar configuração
	configPath := "configs/pipeline.yaml"
	if len(os.Args) > 1 {
		configPath = os.Args[1]
	}
	
	config, err := LoadConfig(configPath)
	if err != nil {
		// Se não conseguir carregar, usar configuração padrão
		log.Printf("Aviso: %v. Usando configuração padrão.", err)
		config = getDefaultConfig()
	}
	
	// Selecionar modo de operação
	mode := os.Getenv("PIPELINE_MODE")
	if mode == "" && len(os.Args) > 2 {
		mode = os.Args[2]
	}
	
	var pipeline *Pipeline
	
	switch mode {
	case "research":
		log.Println("Modo: Pesquisa Profunda")
		pipeline = CreateResearchPipeline(config)
		
	case "custom":
		log.Println("Modo: Pipeline Customizado")
		// Ler steps do ambiente ou argumentos
		stepsStr := os.Getenv("PIPELINE_STEPS")
		if stepsStr == "" && len(os.Args) > 3 {
			stepsStr = os.Args[3]
		}
		steps := strings.Split(stepsStr, ",")
		pipeline = CreateCustomPipeline(config, steps)
		
	default:
		log.Println("Modo: Pipeline Básico")
		pipeline = CreateBasicPipeline(config)
	}
	
	// Input inicial
	initialInput := selectRandomPrompt(config.RandomPrompts)
	
	// Input customizado se fornecido
	if customInput := os.Getenv("PIPELINE_INPUT"); customInput != "" {
		initialInput = customInput
	}
	
	log.Printf("Input inicial: %s", initialInput)
	
	// Executar pipeline
	ctx := context.Background()
	pipeline = pipeline.(*Pipeline)
	pipeline.context = ctx
	
	project, err := pipeline.Execute(initialInput)
	if err != nil {
		log.Fatalf("Erro no pipeline: %v", err)
	}
	
	// Salvar resultados
	saveResults(project)
	
	// Upload para Drive se configurado
	if config.DriveFolderID != "" && project.FinalVideo != "" {
		uploadToDrive(project, config)
	}
	
	// Exibir resumo
	printSummary(project)
}

// getDefaultConfig retorna configuração padrão
func getDefaultConfig() *PipelineConfig {
	return &PipelineConfig{
		Models: map[string]ModelConfig{
			"gpt": {
				Name:         "GPT-5",
				Type:         "text",
				Model:        "gpt-5",
				APIKey:       os.Getenv("OPENAI_API_KEY"),
				BaseURL:      "https://api.openai.com/v1",
				SystemPrompt: "Você é um especialista em criar roteiros para vídeos envolventes.",
				Temperature:  0.7,
				MaxTokens:    4000,
				Timeout:      60,
				RetryAttempts: 3,
			},
			"claude": {
				Name:         "Claude Opus 4.1",
				Type:         "text",
				Model:        "claude-opus-4-1-20250805",
				APIKey:       os.Getenv("ANTHROPIC_API_KEY"),
				BaseURL:      "https://api.anthropic.com/v1",
				SystemPrompt: "Converta takes em prompts JSON estruturados para geração de vídeo.",
				Temperature:  0.5,
				MaxTokens:    2000,
				Timeout:      60,
				RetryAttempts: 3,
			},
			"gemini": {
				Name:         "Gemini 2.5 Pro",
				Type:         "text",
				Model:        "gemini-2.5-pro",
				APIKey:       os.Getenv("GEMINI_API_KEY"),
				BaseURL:      "https://generativelanguage.googleapis.com/v1beta",
				SystemPrompt: "Aprimore prompts de vídeo com detalhes cinematográficos.",
				Temperature:  0.8,
				MaxTokens:    2000,
				Timeout:      60,
				RetryAttempts: 3,
			},
			"veo3": {
				Name:    "Veo3",
				Type:    "video",
				APIKey:  os.Getenv("VEO3_API_KEY"),
				BaseURL: "https://api.veo3.ai/v1",
				Timeout: 300,
				Parameters: map[string]interface{}{
					"quality":    "high",
					"fps":        30,
					"resolution": "1920x1080",
				},
			},
			"cling": {
				Name:    "Cling",
				Type:    "editor",
				APIKey:  os.Getenv("CLING_API_KEY"),
				BaseURL: "https://api.cling.ai/v1",
				Timeout: 600,
				Parameters: map[string]interface{}{
					"transitions":   "smooth",
					"output_format": "mp4",
					"resolution":    "1920x1080",
					"fps":          30,
					"codec":        "h264",
				},
			},
		},
		RandomPrompts: []string{
			"Crie um vídeo sobre o futuro da inteligência artificial",
			"Desenvolva uma história sobre sustentabilidade e tecnologia",
			"Produza um conteúdo sobre inovação em saúde digital",
		},
		DriveFolderID: os.Getenv("DRIVE_FOLDER_ID"),
	}
}

// selectRandomPrompt seleciona um prompt aleatório
func selectRandomPrompt(prompts []string) string {
	if len(prompts) == 0 {
		return "Crie um vídeo inovador sobre tecnologia"
	}
	rand.Seed(time.Now().UnixNano())
	return prompts[rand.Intn(len(prompts))]
}

// saveResults salva resultados do projeto
func saveResults(project *VideoProject) {
	// Salvar JSON do projeto
	projectJSON, _ := json.MarshalIndent(project, "", "  ")
	filename := fmt.Sprintf("output/project_%s.json", project.ID)
	
	// Criar diretório se não existir
	os.MkdirAll("output", 0755)
	
	if err := os.WriteFile(filename, projectJSON, 0644); err != nil {
		log.Printf("Erro ao salvar resultados: %v", err)
	} else {
		log.Printf("Resultados salvos em: %s", filename)
	}
}

// uploadToDrive faz upload do vídeo final para o Drive
func uploadToDrive(project *VideoProject, config *PipelineConfig) {
	if project.FinalVideo == "" {
		log.Println("Nenhum vídeo final para upload")
		return
	}
	
	credentialsPath := os.Getenv("GOOGLE_CREDENTIALS_PATH")
	if credentialsPath == "" {
		credentialsPath = "credentials.json"
	}
	
	uploader, err := NewDriveUploader(credentialsPath)
	if err != nil {
		log.Printf("Erro ao criar uploader do Drive: %v", err)
		return
	}
	
	fileName := fmt.Sprintf("%s.mp4", project.Name)
	driveFile, err := uploader.UploadVideo(project.FinalVideo, fileName, config.DriveFolderID)
	if err != nil {
		log.Printf("Erro no upload para Drive: %v", err)
		return
	}
	
	log.Printf("Upload concluído! Drive ID: %s", driveFile.Id)
}

// printSummary exibe resumo do projeto
func printSummary(project *VideoProject) {
	fmt.Println("\n========================================")
	fmt.Println("           RESUMO DO PROJETO")
	fmt.Println("========================================")
	fmt.Printf("ID:        %s\n", project.ID)
	fmt.Printf("Nome:      %s\n", project.Name)
	fmt.Printf("Status:    %s\n", project.Status)
	fmt.Printf("Pipeline:  %s\n", project.Pipeline)
	fmt.Printf("Takes:     %d\n", len(project.Takes))
	
	if project.CompletedAt != nil {
		duration := project.CompletedAt.Sub(project.CreatedAt)
		fmt.Printf("Duração:   %v\n", duration)
	}
	
	if project.FinalVideo != "" {
		fmt.Printf("Vídeo:     %s\n", project.FinalVideo)
	}
	
	fmt.Println("========================================")
}

// Para importar em outros arquivos:
// import "strconv"
// import "strings"
// import "gopkg.in/yaml.v3"