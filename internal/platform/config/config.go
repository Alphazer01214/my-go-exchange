package config

import (
	"os"

	"github.com/joho/godotenv"
	"gopkg.in/yaml.v3"
)

type Config struct {
	// ServerConfig   ServerConfig   `yaml:"server"`
	Name string
	Host string 
	Port string
	Mode string
	PostgresConfig PostgresConfig `yaml:"postgres"`
	RedisConfig    RedisConfig    `yaml:"cache"`
	MongoConfig    MongoConfig    `yaml:"nosql"`
	JWTConfig      JWTConfig      `yaml:"jwt"`
	KafkaConfig    KafkaConfig    `yaml:"kafka"`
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
	config.Host = "localhost"
	config.Port = port
	config.Mode = "dev"
	return &config
}
