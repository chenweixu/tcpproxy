package relay

import (
	"io"
	"log"
	"net"
	"time"
)

// RelayConn 转发两个TCP连接之间的数据
func RelayConn(src, dst net.Conn) error {
	// 创建双向通道
	ch1 := make(chan error)
	ch2 := make(chan error)
	
	// 从src读取数据并写入dst
	go func() {
		_, err := io.Copy(dst, src)
		ch1 <- err
	}()
	
	// 从dst读取数据并写入src
	go func() {
		_, err := io.Copy(src, dst)
		ch2 <- err
	}()
	
	// 等待任一连接关闭
	select {
	case err := <-ch1:
		return err
	case err := <-ch2:
		return err
	}
}

// SetTCPConnOptions 设置TCP连接的选项
func SetTCPConnOptions(conn *net.TCPConn) {
	// 设置keepalive
	conn.SetKeepAlive(true)
	conn.SetKeepAlivePeriod(30 * time.Second)
	
	// 禁用Nagle算法
	conn.SetNoDelay(true)
}

// AcceptAndHandle 接受连接并处理
func AcceptAndHandle(listener net.Listener, handleFunc func(net.Conn)) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Printf("Accept error: %v", err)
			continue
		}
		
		// 处理连接
		go handleFunc(conn)
	}
}