package config

import (
	"github.com/spf13/viper"
)

// LoadConfig 加载配置文件
func LoadConfig(configPath string) (*AppConfig, error) {
	viper.SetConfigFile(configPath)
	viper.SetConfigType("yaml")
	
	// 读取配置文件
	if err := viper.ReadInConfig(); err != nil {
		return nil, err
	}
	
	// 解析配置到结构体
	config := &AppConfig{}
	if err := viper.Unmarshal(config); err != nil {
		return nil, err
	}
	
	// 解析整个配置，关联client、service和proxy
	config.ParseConfig()
	
	Config = config
	return config, nil
}