package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/credentials"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/sqs"
	"github.com/go-redis/redis/v8"
	"github.com/joho/godotenv"
)

// Mantido no escopo de pacote para compatibilidade caso outros arquivos já o utilizem.
// Nos handlers, prefira usar r.Context().
var ctx = context.Background()

// App struct para injeção de dependência
type App struct {
	RedisClient         *redis.Client
	SqsSvc              *sqs.SQS
	SqsQueueURL         string
	HttpClient          *http.Client
	FlagServiceURL      string
	TargetingServiceURL string
}

func defineAwsSession(region string) (*session.Session, error) {
	environment := os.Getenv("APP_ENV")

	if environment == "development" {
		accessKey := os.Getenv("AWS_ACCESS_KEY_ID")
		secretKey := os.Getenv("AWS_SECRET_ACCESS_KEY")
		endpoint := os.Getenv("AWS_ENDPOINT_URL")

		if accessKey == "" || secretKey == "" || region == "" || endpoint == "" {
			return nil, errors.New("todas as credenciais AWS devem ser definidas em development")
		}

		cfg := &aws.Config{
			Region:      aws.String(region),
			Endpoint:    aws.String(endpoint),
			Credentials: credentials.NewStaticCredentials(accessKey, secretKey, ""),
		}

		return session.NewSession(cfg)
	}

	// Produção/staging: usa a cadeia padrão (env vars, IAM role, etc.)
	return session.NewSession(&aws.Config{Region: aws.String(region)})
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "erro fatal: %v\n", err)
		os.Exit(1)
	}
}

func run() (retErr error) {
	// Carrega .env para dev local antes de inicializar o OTel e ler as variáveis
	_ = godotenv.Load()

	// Contexto cancelado ao receber Ctrl+C (SIGINT) ou SIGTERM (Docker/K8s)
	runCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// --- OpenTelemetry (Logs) ---
	shutdownLogger, err := initLogger(runCtx)
	if err != nil {
		return fmt.Errorf("falha ao inicializar logger OTel: %w", err)
	}
	defer func() {
		// Registra o erro final antes do flush para que ele também seja enviado ao OTel
		if retErr != nil {
			slog.Error("aplicação encerrada com erro", "error", retErr)
		}
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdownLogger(shutdownCtx); err != nil {
			fmt.Fprintf(os.Stderr, "erro ao encerrar LoggerProvider: %v\n", err)
		}
	}()

	// --- Configuração ---
	port := os.Getenv("PORT")
	if port == "" {
		port = "8004"
	}

	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		return errors.New("REDIS_URL deve ser definida (ex: redis://localhost:6379)")
	}

	flagSvcURL := os.Getenv("FLAG_SERVICE_URL")
	if flagSvcURL == "" {
		return errors.New("FLAG_SERVICE_URL deve ser definida")
	}

	targetingSvcURL := os.Getenv("TARGETING_SERVICE_URL")
	if targetingSvcURL == "" {
		return errors.New("TARGETING_SERVICE_URL deve ser definida")
	}

	sqsQueueURL := os.Getenv("AWS_SQS_URL")
	awsRegion := os.Getenv("AWS_REGION")

	if sqsQueueURL == "" {
		slog.WarnContext(runCtx, "AWS_SQS_URL não definida. Eventos não serão enviados.")
	}
	if awsRegion == "" && sqsQueueURL != "" {
		return errors.New("AWS_REGION deve ser definida para usar SQS")
	}

	// --- Inicializa Clientes ---

	// Cliente Redis
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		return fmt.Errorf("não foi possível parsear a URL do Redis: %w", err)
	}
	rdb := redis.NewClient(opt)
	defer func() {
		if err := rdb.Close(); err != nil {
			slog.Warn("erro ao fechar conexão com o Redis", "error", err)
		}
	}()

	pingCtx, cancelPing := context.WithTimeout(runCtx, 5*time.Second)
	defer cancelPing()

	if _, err := rdb.Ping(pingCtx).Result(); err != nil {
		return fmt.Errorf("não foi possível conectar ao Redis: %w", err)
	}
	slog.InfoContext(runCtx, "Conectado ao Redis com sucesso!")

	// Cliente SQS (AWS SDK)
	var sqsSvc *sqs.SQS
	if sqsQueueURL != "" {
		sess, err := defineAwsSession(awsRegion)
		if err != nil {
			return fmt.Errorf("não foi possível criar sessão AWS: %w", err)
		}
		sqsSvc = sqs.New(sess)
		slog.InfoContext(runCtx, "Cliente SQS inicializado com sucesso.")
	}

	// Cliente HTTP (com timeout)
	httpClient := &http.Client{
		Timeout: 5 * time.Second,
	}

	// Cria a instância da App
	app := &App{
		RedisClient:         rdb,
		SqsSvc:              sqsSvc,
		SqsQueueURL:         sqsQueueURL,
		HttpClient:          httpClient,
		FlagServiceURL:      flagSvcURL,
		TargetingServiceURL: targetingSvcURL,
	}

	// --- Rotas ---
	mux := http.NewServeMux()
	mux.HandleFunc("/health", app.healthHandler)
	mux.HandleFunc("/evaluate", app.evaluationHandler)

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		slog.InfoContext(runCtx, "Serviço de Avaliação (Go) rodando", slog.String("port", port))
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
		close(serverErr)
	}()

	select {
	case err := <-serverErr:
		return err
	case <-runCtx.Done():
		slog.Info("Sinal de encerramento recebido, finalizando servidor...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	}
}