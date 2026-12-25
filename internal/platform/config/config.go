package config

import (
	"os"
	"strconv"

	"github.com/joho/godotenv"
	"gopkg.in/yaml.v3"
)

type Config struct {
	// ServerConfig   ServerConfig   `yaml:"server"`
	Name           string
	Host           string
	Port           string
	Mode           string
	PostgresConfig PostgresConfig `yaml:"postgres"`
	RedisConfig    RedisConfig    `yaml:"cache"`
	MongoConfig    MongoConfig    `yaml:"nosql"`
	JWTConfig      JWTConfig      `yaml:"jwt"`
	KafkaConfig    KafkaConfig    `yaml:"kafka"`
	Simulation     struct {
		InitialUSDT string `yaml:"initial_usdt"`
	} `yaml:"simulation"`
	Binance struct {
		Endpoint string   `yaml:"endpoint"`
		Symbols  []string `yaml:"symbols"`
	} `yaml:"binance"`
}

type ServerConfig struct {
	Host string `yaml:"host"`
	Port string `yaml:"port"`
	Mode string `yaml:"mode"` // dev/release
}
type PostgresConfig struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	User     string `yaml:"user"`
	Password string `yaml:"password"`
	Database string `yaml:"database"`
	SSLMode  bool   `yaml:"ssl_mode"`
}

type RedisConfig struct {
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
	User string `yaml:"user"`
}

type MongoConfig struct {
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
}

type KafkaConfig struct {
	Brokers []string `yaml:"brokers"`
}

type JWTConfig struct {
	Secret     string `yaml:"secret"`
	Expiration struct {
		AccessMs  int64 `yaml:"access_ms"`
		RefreshMs int64 `yaml:"refresh_ms"`
	} `yaml:"expiration"`
}

func Load(serviceName string, port string) *Config {
	_ = godotenv.Load(".env")
	data, err := os.ReadFile("config.yaml")
	if os.IsNotExist(err) {
		data, err = os.ReadFile("config/config.yaml")
	}
	if err != nil {
		panic(err)
	}
	var config Config
	if err := yaml.Unmarshal(data, &config); err != nil {
		panic(err)
	}
	if v := os.Getenv("EXCHANGE_PG_HOST"); v != "" {
		config.PostgresConfig.Host = v
	}
	if v := os.Getenv("EXCHANGE_PG_PORT"); v != "" {
		port, err := strconv.Atoi(v)
		if err != nil || port < 1 || port > 65535 {
			panic("invalid EXCHANGE_PG_PORT")
		}
		config.PostgresConfig.Port = port
	}
	if v := os.Getenv("EXCHANGE_PG_USER"); v != "" {
		config.PostgresConfig.User = v
	}
	if v := os.Getenv("EXCHANGE_PG_DATABASE"); v != "" {
		config.PostgresConfig.Database = v
	}
	if v := os.Getenv("EXCHANGE_PG_PASSWORD"); v != "" {
		config.PostgresConfig.Password = v
	}
	if v := os.Getenv("EXCHANGE_JWT_SECRET"); v != "" {
		config.JWTConfig.Secret = v
	}
	config.Name = serviceName
	config.Host = "localhost"
	config.Port = port
	config.Mode = "dev"
	return &config
}
