package config

import "os"

type Config struct {
	Port    string
	ConnStr string
}

func LoadConfig() *Config {
	return &Config{
		Port:    getEnvStr("PORT", "8080"),
		ConnStr: getEnvStr("DB_CONN_STR", "postgres://user:password@localhost:5432/dbname?sslmode=disable"),
	}
}

func getEnvStr(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}
