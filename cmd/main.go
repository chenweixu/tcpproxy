package main

import (
	"flag"
	"log"
	"path/filepath"
	"strings"

	"tcpproxy/config"
	"tcpproxy/internal/proxyclient"
	"tcpproxy/internal/proxyserver"
)

func main() {
	// 定义命令行参数
	var configPath string
	flag.StringVar(&configPath, "c", "config.yaml", "配置文件路径")
	flag.Parse()

	// 加载配置文件
	absConfigPath, err := filepath.Abs(configPath)
	if err != nil {
		log.Fatalf("Failed to get absolute path of config file: %v", err)
	}

	appConfig, err := config.LoadConfig(absConfigPath)
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// 从配置文件获取运行模式
	runMode := appConfig.RunMode
	if runMode != "client" && runMode != "server" {
		log.Fatalf("Invalid runMode in config: %s, must be 'client' or 'server'", runMode)
	}

	// 根据运行模式启动相应的组件
	switch runMode {
	case "client":
		runClientModel(appConfig)
	case "server":
		runServerModel(appConfig)
	}
}

func runClientModel(appConfig *config.AppConfig) {
	// 检查是否有启用的客户端通道
	hasEnabledChannels := false
	for _, channel := range appConfig.ChannelMap {
		if channel.Enable && channel.ClientPort > 0 && len(channel.ActiveProxies) > 0 {
			hasEnabledChannels = true
			break
		}
	}
	if !hasEnabledChannels {
		log.Fatalf("No enabled channels with active proxies found for client mode")
	}
	startClient(appConfig)
}

func runServerModel(appConfig *config.AppConfig) {
	// 检查服务器名称是否配置
	serverNames := appConfig.ServerModeName
	if len(serverNames) == 0 {
		log.Fatalf("ServerModeName is required in server mode")
	}

	// 遍历所有服务器名称
	for _, serverName := range serverNames {
		// 复制配置并设置当前服务器名称
		configCopy := *appConfig
		configCopy.ServerModeName = []string{serverName}

		// 检查是否有启用的通道和该服务器的端口配置
		hasValidPorts := false
		for _, channel := range appConfig.ChannelMap {
			if !channel.Enable {
				continue
			}
			// 检查通道中是否包含当前服务器
			for _, proxyName := range channel.Proxy {
				if strings.EqualFold(proxyName, serverName) {
					hasValidPorts = true
					break
				}
			}
			if hasValidPorts {
				break
			}
		}
		if !hasValidPorts {
			log.Fatalf("No ports configured for server '%s' in enabled channels", serverName)
		}

		// 启动服务器
		go func(config *config.AppConfig) {
			startServer(config)
		}(&configCopy)
	}

	// 保持主goroutine运行
	select {}
}

// startClient 启动客户端
func startClient(appConfig *config.AppConfig) {
	client := proxyclient.NewClient(appConfig)
	log.Println("Starting TCP proxy client...")
	if err := client.Start(); err != nil {
		log.Fatalf("Client stopped with error: %v", err)
	}
}

// startServer 启动服务器
func startServer(appConfig *config.AppConfig) {
	server := proxyserver.NewServer(appConfig)
	log.Println("Starting TCP proxy server...")
	if err := server.Start(); err != nil {
		log.Fatalf("Server stopped with error: %v", err)
	}
}
