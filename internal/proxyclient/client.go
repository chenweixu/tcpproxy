package proxyclient

import (
	"fmt"
	"log"
	"math/rand"
	"net"
	"sync"
	"time"

	"tcpproxy/config"
	"tcpproxy/internal/handshake"
	"tcpproxy/internal/relay"
)

// Client TCP代理客户端

type Client struct {
	appConfig        *config.AppConfig
	invalidAddresses map[string]time.Time // 存储失效的地址和失效时间
	mu               sync.RWMutex         // 用于保护invalidAddresses的互斥锁
}

// NewClient 创建一个新的客户端实例
func NewClient(appConfig *config.AppConfig) *Client {
	client := &Client{
		appConfig:        appConfig,
		invalidAddresses: make(map[string]time.Time),
	}
	// 启动定期清理失效列表的goroutine
	go client.cleanInvalidAddressesPeriodically()
	return client
}

// Start 启动客户端
func (c *Client) Start() error {
	for _, channel := range c.appConfig.ChannelMap {
		// 只启动启用的通道
		if !channel.Enable || len(channel.ActiveProxies) == 0 {
			log.Printf("Skipping channel %s, not enabled or no active proxies", channel.Name)
			continue
		}
		go c.startChannel(channel)
	}

	// 保持运行
	select {}
}

// startChannel 启动特定通道的监听
func (c *Client) startChannel(channel config.Channel) {
	addr := fmt.Sprintf(":%d", channel.ClientPort)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		log.Printf("Failed to listen on %s: %v", addr, err)
		return
	}
	defer listener.Close()

	log.Printf("Client listening on %s for channel %s", addr, channel.Name)

	// 接受连接并处理
	relay.AcceptAndHandle(listener, func(conn net.Conn) {
		c.handleConnection(conn, channel)
	})
}

// handleConnection 处理客户端连接
func (c *Client) handleConnection(clientConn net.Conn, channel config.Channel) {
	defer clientConn.Close()

	destAddr := net.JoinHostPort(channel.DestServer.IP, fmt.Sprintf("%d", channel.DestServer.Port))

	channelInfo := fmt.Sprintf("channel: %s, from: %s, to: %s", channel.Name, clientConn.RemoteAddr(), destAddr)

	// 选择代理服务器和端口
	proxyConn, err := c.selectAndConnectProxy(channel)
	if err != nil {
		log.Printf("Failed select proxy server, %s, err: %v", channelInfo, err)
		return
	}
	defer proxyConn.Close()

	// 发送握手包
	handshakeData := handshake.GenerateHandshake()
	_, err = proxyConn.Write(handshakeData)
	if err != nil {
		log.Printf("Failed send handshake, %s, err: %v", channelInfo, err)
		return
	}

	// 等待握手响应
	handshakeBuf := make([]byte, 1024)
	_, err = proxyConn.Read(handshakeBuf)
	if err != nil {
		log.Printf("Failed read handshake response, %s, err: %v", channelInfo, err)
		return
	}

	// 验证握手响应
	if !handshake.VerifyHandshakeClient(handshakeBuf) {
		log.Printf("Invalid handshake response, %s, response: %s", channelInfo, handshakeBuf)
		return
	}

	log.Printf("Received connection, %s, proxyServer: %s:%d", channelInfo, proxyConn.RemoteAddr().String(), channel.DestServer.Port)

	// 开始转发数据
	err = relay.RelayConn(clientConn, proxyConn)
	if err != nil {
		log.Printf("Relay error, %s, err: %v", channelInfo, err)
	}
}

// selectAndConnectProxy 选择一个代理服务器并连接
func (c *Client) selectAndConnectProxy(channel config.Channel) (net.Conn, error) {
	// 最多尝试5次选择代理服务器
	const maxRetries = 5
	var lastErr error

	for attempt := 1; attempt <= maxRetries; attempt++ {
		// 过滤出有效的代理地址
		validProxies := make([]config.ProxyInfo, 0)
		for _, proxy := range channel.ActiveProxies {
			// 检查代理是否在失效列表中
			c.mu.RLock()
			_, invalid := c.invalidAddresses[proxy.IP]
			c.mu.RUnlock()
			if !invalid {
				validProxies = append(validProxies, proxy)
			}
		}

		// 如果没有有效的代理，返回错误
		if len(validProxies) == 0 {
			return nil, fmt.Errorf("no valid proxies available")
		}

		// 随机选择一个代理服务器
		randomIndex := rand.Intn(len(validProxies))
		selectedProxy := validProxies[randomIndex]

		// 从代理服务器的端口列表中随机选择一个端口
		if len(selectedProxy.Ports) == 0 {
			lastErr = fmt.Errorf("no ports available for proxy %s", selectedProxy.IP)
			continue
		}
		randomPortIndex := rand.Intn(len(selectedProxy.Ports))
		selectedPort := selectedProxy.Ports[randomPortIndex]

		// 连接到代理服务器
		proxyAddr := net.JoinHostPort(selectedProxy.IP, fmt.Sprintf("%d", selectedPort))
		conn, err := net.DialTimeout("tcp", proxyAddr, 5*time.Second)
		if err != nil {
			// 将失效的代理添加到失效列表
			c.mu.Lock()
			c.invalidAddresses[proxyAddr] = time.Now()
			c.mu.Unlock()
			lastErr = fmt.Errorf("failed to connect to proxy %s: %v", proxyAddr, err)
			continue
		}

		// 设置TCP连接选项
		tcpConn, ok := conn.(*net.TCPConn)
		if !ok {
			conn.Close()
			lastErr = fmt.Errorf("failed to cast to TCPConn")
			continue
		}
		relay.SetTCPConnOptions(tcpConn)

		return conn, nil
	}

	// 尝试次数超过最大值，返回最后一次的错误
	return nil, fmt.Errorf("failed to connect to any proxy after %d attempts: %v", maxRetries, lastErr)
}

// cleanInvalidAddressesPeriodically 定期清理失效的代理地址列表
func (c *Client) cleanInvalidAddressesPeriodically() {
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		c.mu.Lock()
		now := time.Now()
		for addr, invalidTime := range c.invalidAddresses {
			// 如果失效时间已经超过20分钟，则从失效列表中移除
			if now.Sub(invalidTime) > 20*time.Minute {
				delete(c.invalidAddresses, addr)
			}
		}
		c.mu.Unlock()
	}
}
