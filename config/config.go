package config

import (
	"fmt"
	"log"
	"strings"
)

// Config 项目配置
var Config *AppConfig

// AppConfig 应用配置结构体
type AppConfig struct {
	RunMode        string        `mapstructure:"runMode"`
	ServerModeName []string      `mapstructure:"serverModeName"`
	Clients        []Client      `mapstructure:"client"`
	Services       []Service     `mapstructure:"service"`
	ProxyServers   []ProxyServer `mapstructure:"proxyServer"`
	ChannelMap     []Channel     `mapstructure:"channelMap"`
}

// Client 客户端配置
type Client struct {
	Name string `mapstructure:"name"`
	Port int    `mapstructure:"port"`
}

// Service 服务配置
type Service struct {
	Name string `mapstructure:"name"`
	IP   string `mapstructure:"ip"`
	Port int    `mapstructure:"port"`
}

// ProxyServer 代理服务器配置
type ProxyServer struct {
	Name  string `mapstructure:"name"`
	IP    string `mapstructure:"ip"`
	Ports string `mapstructure:"ports"`
}

// Channel 通道配置结构体
type Channel struct {
	Name    string   `mapstructure:"name"`
	Enable  bool     `mapstructure:"enable"`
	Client  string   `mapstructure:"client"`
	Service string   `mapstructure:"service"`
	Proxy   []string `mapstructure:"proxy"`

	// 内部处理后的值
	ClientPort    int
	DestServer    DestServer
	ActiveProxies []ProxyInfo
}

// DestServer 目标服务器配置
type DestServer struct {
	IP   string
	Port int
}

// ProxyInfo 代理服务器信息
type ProxyInfo struct {
	IP    string
	Ports []int
}

// ProxyMap 代理服务器映射配置（为了兼容旧的方法，保留此结构体）
type ProxyMap struct {
	Name   string
	Enable bool
	IP     string
	Ports  string
}

// getPortsRange 获取端口范围
func getPortsRange(start string, end string) []int {
	startPort := ParsePort(start)
	endPort := ParsePort(end)
	if startPort <= 0 || endPort <= 0 || startPort > endPort {
		return nil
	}
	ports := make([]int, 0)
	for port := startPort; port <= endPort; port++ {
		ports = append(ports, port)
	}
	return ports
}

// ParsePorts 解析端口字符串
func ParsePorts(portsStr string) []int {
	ports := make([]int, 0)

	// 解析端口字符串
	portParts := strings.Split(portsStr, ",")
	for _, portPart := range portParts {
		if strings.Contains(portPart, "-") {
			// 处理端口范围
			portRange := strings.Split(portPart, "-")
			if len(portRange) == 2 {
				portsRange := getPortsRange(portRange[0], portRange[1])
				if portsRange != nil {
					ports = append(ports, portsRange...)
				}
			}
		} else {
			// 处理单个端口
			port := ParsePort(portPart)
			if port > 0 {
				ports = append(ports, port)
			}
		}
	}

	return ports
}

// ParseProxyMap 解析代理服务器映射配置
func (c *Channel) ParseProxyMap() {
	// 这个方法现在只作为兼容性保留
}

// ParsePort 解析端口字符串为整数
func ParsePort(portStr string) int {
	var port int
	_, err := fmt.Sscanf(portStr, "%d", &port)
	if err != nil {
		return 0
	}
	return port
}

// ParseConfig 解析整个配置，关联client、service和proxy，并验证client端口唯一性
func (c *AppConfig) ParseConfig() {
	// 创建一个map来跟踪每个client端口已经关联的service
	clientPortToService := make(map[int]string)

	// 处理每个通道
	for i := range c.ChannelMap {
		channel := &c.ChannelMap[i]
		if !channel.Enable {
			continue
		}

		// 设置客户端端口
		channel.ClientPort = c.GetClientPortByName(channel.Client)
		if channel.ClientPort <= 1024 {
			log.Printf("警告: 通道 %s 的客户端端口无效\n", channel.Name)
			continue
		}

		// 设置目标服务器
		service := c.GetServiceByName(channel.Service)
		if service.IP == "" || service.Port <= 0 {
			log.Printf("警告: 通道 %s 的目标服务无效\n", channel.Name)
			continue
		}
		channel.DestServer = service

		// 验证client端口唯一性规则：一个client端口只能对应一个service
		serviceKey := fmt.Sprintf("%s:%d", service.IP, service.Port)
		if existingService, exists := clientPortToService[channel.ClientPort]; exists {
			if existingService != serviceKey {
				log.Panicf("错误: 端口 %d 已关联到服务 %s, 不能再关联到不同的服务 %s\n",
					channel.ClientPort, existingService, serviceKey)
				// 为了不中断整个配置解析，可以选择跳过这个通道或者报错
				continue
			}
		} else {
			// 首次关联，记录client端口和service的映射
			clientPortToService[channel.ClientPort] = serviceKey
		}

		// 设置活跃代理服务器
		channel.ActiveProxies = c.GetActiveProxiesByNames(channel.Proxy)
	}
}

// GetClientPortByName 根据客户端名称获取端口
func (c *AppConfig) GetClientPortByName(clientName string) int {
	for _, client := range c.Clients {
		if client.Name == clientName {
			return client.Port
		}
	}
	return 0
}

// GetServiceByName 根据服务名称获取目标服务器信息
func (c *AppConfig) GetServiceByName(serviceName string) DestServer {
	for _, service := range c.Services {
		if service.Name == serviceName {
			return DestServer{
				IP:   service.IP,
				Port: service.Port,
			}
		}
	}
	return DestServer{}
}

// GetActiveProxiesByNames 根据代理名称列表获取活跃代理服务器信息
func (c *AppConfig) GetActiveProxiesByNames(proxyNames []string) []ProxyInfo {
	activeProxies := make([]ProxyInfo, 0)
	proxyNameMap := make(map[string]bool)
	for _, name := range proxyNames {
		proxyNameMap[name] = true
	}

	for _, proxyServer := range c.ProxyServers {
		if _, exists := proxyNameMap[proxyServer.Name]; exists {
			ports := ParsePorts(proxyServer.Ports)
			if len(ports) > 0 {
				activeProxies = append(activeProxies, ProxyInfo{
					IP:    proxyServer.IP,
					Ports: ports,
				})
			}
		}
	}

	return activeProxies
}

// GetProxyServerByName 根据名称获取代理服务器信息
func (c *AppConfig) GetProxyServerByName(proxyName string) (ProxyServer, bool) {
	for _, proxyServer := range c.ProxyServers {
		if proxyServer.Name == proxyName {
			return proxyServer, true
		}
	}
	return ProxyServer{}, false
}
