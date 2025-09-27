package proxyserver

import (
	"fmt"
	"log"
	"net"
	"strings"

	"tcpproxy/config"
	"tcpproxy/internal/handshake"
	"tcpproxy/internal/relay"
)

// Server TCP代理服务器

type Server struct {
	appConfig *config.AppConfig
}

// NewServer 创建一个新的服务器实例
func NewServer(appConfig *config.AppConfig) *Server {
	return &Server{
		appConfig: appConfig,
	}
}

// Start 启动服务器
func (s *Server) Start() error {
	// 获取服务器名称
	serverNames := s.appConfig.ServerModeName
	if len(serverNames) == 0 {
		return fmt.Errorf("server name is required")
	}

	// 我们假设serverNames数组中只有一个服务器名称
	serverName := serverNames[0]
	log.Printf("Starting server mode with name: %s", serverName)

	// 获取当前服务器的配置
	proxyServer, exists := s.appConfig.GetProxyServerByName(serverName)
	if !exists {
		return fmt.Errorf("proxy server '%s' not found in configuration", serverName)
	}

	// 解析当前服务器的端口
	ports := config.ParsePorts(proxyServer.Ports)
	if len(ports) == 0 {
		return fmt.Errorf("no valid ports configured for server '%s'", serverName)
	}

	// 收集所有需要监听的端口以及对应的通道
	portMap := make(map[int]struct{})
	channelPortMap := make(map[int][]config.Channel)

	// 找出所有使用该服务器的通道
	for _, channel := range s.appConfig.ChannelMap {
		if !channel.Enable {
			continue
		}
		// 检查通道中是否包含当前服务器
		for _, proxyName := range channel.Proxy {
			if strings.EqualFold(proxyName, serverName) {
				// 为该通道的所有端口关联此通道
				for _, port := range ports {
					portMap[port] = struct{}{}
					channelPortMap[port] = append(channelPortMap[port], channel)
				}
				break
			}
		}
	}

	// 检查是否有端口需要监听
	if len(portMap) == 0 {
		return fmt.Errorf("no ports to listen for server '%s'", serverName)
	}

	// 对每个端口启动监听
	for port := range portMap {
		go s.listenPort(channelPortMap[port], port)
	}

	// 保持运行
	select {}
}

// listenPort 监听指定端口
func (s *Server) listenPort(channels []config.Channel, port int) {
	addr := fmt.Sprintf(":%d", port)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		log.Printf("Failed to listen on %s: %v", addr, err)
		return
	}
	defer listener.Close()

	// 记录监听的通道名称
	channelNames := make([]string, 0, len(channels))
	for _, ch := range channels {
		channelNames = append(channelNames, ch.Name)
	}
	log.Printf("Server listening on %s for channels: %v", addr, channelNames)

	// 接受连接并处理
	relay.AcceptAndHandle(listener, func(conn net.Conn) {
		s.handleConnection(conn, channels)
	})
}

// handleConnection 处理服务器连接
func (s *Server) handleConnection(proxyConn net.Conn, channels []config.Channel) {
	defer proxyConn.Close()

	// 对于服务器模式，我们只需要使用第一个通道的目标服务器
	// 实际上，在同一个端口上的多个通道应该指向相同的目标服务器
	// 这里我们选择第一个有效的通道
	var selectedChannel config.Channel
	for _, ch := range channels {
		if ch.DestServer.IP != "" && ch.DestServer.Port > 0 {
			selectedChannel = ch
			break
		}
	}

	if selectedChannel.DestServer.IP == "" || selectedChannel.DestServer.Port <= 0 {
		log.Printf("No valid destination server found for connection from %s", proxyConn.RemoteAddr())
		return
	}

	destAddr := net.JoinHostPort(selectedChannel.DestServer.IP, fmt.Sprintf("%d", selectedChannel.DestServer.Port))
	log.Printf("Received connection from %s, to %s", proxyConn.RemoteAddr(), destAddr)

	// 读取握手包
	handshakeBuf := make([]byte, 1024)
	n, err := proxyConn.Read(handshakeBuf)
	if err != nil {
		log.Printf("Failed to read handshake: %v", err)
		return
	}

	// 验证握手包
	handshakeData := handshakeBuf[:n]
	if !handshake.VerifyHandshakeServer(handshakeData) {
		log.Printf("Invalid handshake from %s", proxyConn.RemoteAddr())
		return
	}

	// 发送握手响应
	_, err = proxyConn.Write([]byte("OK"))
	if err != nil {
		log.Printf("Failed to send handshake response: %v", err)
		return
	}

	// 连接到目标服务器
	destConn, err := net.Dial("tcp", destAddr)
	if err != nil {
		log.Printf("Failed to connect to target %s: %v", destAddr, err)
		return
	}
	defer destConn.Close()

	// 开始转发数据
	err = relay.RelayConn(proxyConn, destConn)
	if err != nil {
		log.Printf("Relay error: %v", err)
	}
}
