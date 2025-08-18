package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io/ioutil"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/micmonay/keybd_event"
	"github.com/tebeka/selenium"
	"github.com/tebeka/selenium/chrome"
)

// 用户配置结构体
type UserConfig struct {
	Name       string   `json:"name"`
	Contacts   []string `json:"contacts"`
	Message    string   `json:"message"`
	CookiePath string   `json:"cookie_path"`
	// 移除鼠标坐标依赖，改用元素定位
}

// 全局配置
type Config struct {
	Users           []UserConfig `json:"users"`
	ActiveUserIndex int          `json:"active_user_index"`
	SendTime        string       `json:"send_time"` // 定时发送时间，格式: "15:04"
}

const (
	configPath    = "xuhuohua_config.json"
	screenshotDir = "screenshots"
)

var (
	config Config
	port   int
)

func init() {
	flag.IntVar(&port, "port", 9515, "ChromeDriver端口")
	flag.Parse()

	// 确保截图目录存在
	if err := os.MkdirAll(screenshotDir, 0755); err != nil {
		fmt.Printf("创建截图目录失败: %v\n", err)
	}

	// 加载配置
	loadConfig()
}

// 加载配置文件
func loadConfig() {
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		// 使用默认配置
		config = Config{
			Users: []UserConfig{
				{
					Name:       "示例用户",
					Contacts:   []string{"联系人1", "联系人2"},
					Message:    "[自动程序发送]续火花咯！",
					CookiePath: "douyin_cookies.txt",
				},
			},
			ActiveUserIndex: 0,
			SendTime:        "00:05",
		}
		saveConfig()
		return
	}

	data, err := ioutil.ReadFile(configPath)
	if err != nil {
		fmt.Printf("读取配置文件失败: %v\n", err)
		return
	}

	if err := json.Unmarshal(data, &config); err != nil {
		fmt.Printf("解析配置文件失败: %v\n", err)
		return
	}

	fmt.Printf("成功加载 %d 个用户配置\n", len(config.Users))
}

// 保存配置文件
func saveConfig() error {
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}

	return ioutil.WriteFile(configPath, data, 0644)
}

// 初始化浏览器驱动
func initDriver() (selenium.WebDriver, error) {
	opts := []selenium.ServiceOption{
		selenium.Output(os.Stderr), // 输出调试信息
	}

	service, err := selenium.NewChromeDriverService("chromedriver", port, opts...)
	if err != nil {
		return nil, fmt.Errorf("启动ChromeDriver失败: %v", err)
	}
	defer service.Stop()

	caps := selenium.Capabilities{"browserName": "chrome"}

	// 配置Chrome选项
	chromeCaps := chrome.Capabilities{
		Args: []string{
			// "--headless", // 无头模式，注释掉可看到浏览器操作
			"--disable-gpu",
			"--window-size=1920,1080",
			"--disable-blink-features=AutomationControlled",
			"--user-agent=Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/114.0.0.0 Safari/537.36",
		},
	}
	caps.AddChrome(chromeCaps)

	// 连接到WebDriver
	driver, err := selenium.NewRemote(caps, fmt.Sprintf("http://localhost:%d/wd/hub", port))
	if err != nil {
		return nil, fmt.Errorf("连接到WebDriver失败: %v", err)
	}

	return driver, nil
}

// 保存截图
func saveScreenshot(driver selenium.WebDriver, name, userName string) error {
	userDir := filepath.Join(screenshotDir, userName)
	if err := os.MkdirAll(userDir, 0755); err != nil {
		return err
	}

	// 获取截图字节
	screenshot, err := driver.Screenshot()
	if err != nil {
		return err
	}

	// 将[]byte转换为io.Reader
	img, _, err := image.Decode(bytes.NewReader(screenshot))
	if err != nil {
		return err
	}

	file, err := os.Create(filepath.Join(userDir, fmt.Sprintf("%s_%d.png", name, time.Now().Unix())))
	if err != nil {
		return err
	}
	defer file.Close()

	return png.Encode(file, img)
}

// 保存Cookies
func saveCookies(driver selenium.WebDriver, path string) error {
	cookies, err := driver.GetCookies()
	if err != nil {
		return err
	}

	data, err := json.MarshalIndent(cookies, "", "  ")
	if err != nil {
		return err
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	return ioutil.WriteFile(path, data, 0644)
}

// 加载Cookies
func loadCookies(driver selenium.WebDriver, path string) error {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return fmt.Errorf("cookie文件不存在: %s", path)
	}

	data, err := ioutil.ReadFile(path)
	if err != nil {
		return err
	}

	var cookies []selenium.Cookie
	if err := json.Unmarshal(data, &cookies); err != nil {
		return err
	}

	for _, cookie := range cookies {
		if err := driver.AddCookie(&cookie); err != nil {
			fmt.Printf("添加cookie失败: %v\n", err)
		}
	}

	return nil
}

// 登录并保存Cookies
func loginAndSaveCookies(driver selenium.WebDriver, cookiePath string) error {
	if err := driver.Get("https://www.douyin.com/"); err != nil {
		return err
	}

	fmt.Println("请在30秒内手动扫码登录...")
	time.Sleep(30 * time.Second)

	return saveCookies(driver, cookiePath)
}

// 查找元素并等待
func findElementWithWait(driver selenium.WebDriver, by, selector string, timeout time.Duration) (selenium.WebElement, error) {
	endTime := time.Now().Add(timeout)
	for time.Now().Before(endTime) {
		elem, err := driver.FindElement(by, selector)
		if err == nil {
			displayed, err := elem.IsDisplayed()
			if err == nil && displayed {
				return elem, nil
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	return nil, fmt.Errorf("超时未找到元素: %s", selector)
}

// 模拟键盘按键
func pressEnter() error {
	// 初始化键盘
	kb, err := keybd_event.NewKeyBonding()
	if err != nil {
		return err
	}

	// 设置要按的键为Enter
	kb.SetKeys(keybd_event.VK_ENTER)

	// 按下并释放
	err = kb.Press()
	if err != nil {
		return err
	}
	err = kb.Release()
	if err != nil {
		return err
	}
	return nil
}

// 发送消息给联系人
func sendMessageToContact(driver selenium.WebDriver, contact string, message string, user UserConfig) bool {
	fmt.Printf("准备向 %s 发送消息...\n", contact)

	// 查找并点击私信按钮（使用元素定位替代坐标点击）
	try := 0
	var messageBtn selenium.WebElement
	var err error
	for try < 3 {
		messageBtn, err = findElementWithWait(driver, selenium.ByXPATH,
			"//button[contains(@class, 'message') or contains(@aria-label, '消息')]",
			10*time.Second)
		if err == nil {
			break
		}
		try++
		time.Sleep(2 * time.Second)
	}

	if err != nil {
		fmt.Printf("未找到私信按钮: %v\n", err)
		return false
	}

	if err := messageBtn.Click(); err != nil {
		fmt.Printf("点击私信按钮失败: %v\n", err)
		return false
	}
	time.Sleep(3 * time.Second)

	// 查找联系人
	contactSelectors := []string{
		fmt.Sprintf("//div[contains(text(), '%s')]", contact),
		fmt.Sprintf("//span[contains(text(), '%s')]", contact),
		fmt.Sprintf("//div[contains(., '%s')]", contact),
	}

	var contactElem selenium.WebElement
	for _, selector := range contactSelectors {
		contactElem, err = findElementWithWait(driver, selenium.ByXPATH, selector, 5*time.Second)
		if err == nil {
			break
		}
	}

	if err != nil {
		fmt.Printf("未找到联系人 %s: %v\n", contact, err)
		return false
	}

	if err := contactElem.Click(); err != nil {
		fmt.Printf("点击联系人失败: %v\n", err)
		return false
	}
	time.Sleep(2 * time.Second)

	// 查找输入框
	inputSelectors := []string{
		"//textarea",
		"//div[@contenteditable='true']",
	}

	var inputElem selenium.WebElement
	for _, selector := range inputSelectors {
		inputElem, err = findElementWithWait(driver, selenium.ByXPATH, selector, 5*time.Second)
		if err == nil {
			break
		}
	}

	if err != nil {
		fmt.Printf("未找到输入框: %v\n", err)
		return false
	}

	// 输入消息
	if err := inputElem.Clear(); err != nil {
		fmt.Printf("清空输入框失败: %v\n", err)
	}

	if err := inputElem.SendKeys(message); err != nil {
		fmt.Printf("输入消息失败: %v\n", err)
		return false
	}
	time.Sleep(1 * time.Second)

	// 发送消息
	if err := inputElem.SendKeys(selenium.EnterKey); err != nil {
		fmt.Printf("发送消息失败，尝试用键盘发送: %v\n", err)
		if err := pressEnter(); err != nil {
			fmt.Printf("键盘发送也失败: %v\n", err)
			return false
		}
		time.Sleep(1 * time.Second)
	}

	fmt.Printf("已向 %s 发送消息\n", contact)
	return true
}

// 为指定用户发送消息
func sendMessagesForUser(user UserConfig) bool {
	var err error
	driver, err := initDriver()
	if err != nil {
		fmt.Printf("初始化浏览器失败: %v\n", err)
		return false
	}
	defer driver.Quit()

	// 访问抖音并加载Cookies
	if err := driver.Get("https://www.douyin.com/"); err != nil {
		fmt.Printf("访问抖音失败: %v\n", err)
		return false
	}

	if err := loadCookies(driver, user.CookiePath); err != nil {
		fmt.Printf("加载Cookies失败，需要手动登录: %v\n", err)
		if err := loginAndSaveCookies(driver, user.CookiePath); err != nil {
			fmt.Printf("登录失败: %v\n", err)
			return false
		}
		driver.Refresh()
	}
	time.Sleep(5 * time.Second)

	// 保存首页截图
	if err := saveScreenshot(driver, "home", user.Name); err != nil {
		fmt.Printf("保存截图失败: %v\n", err)
	}

	// 向所有联系人发送消息
	successCount := 0
	for _, contact := range user.Contacts {
		if sendMessageToContact(driver, contact, user.Message, user) {
			successCount++
		}
		time.Sleep(3 * time.Second)
	}

	fmt.Printf("用户 %s 消息发送完成，成功: %d/%d\n", user.Name, successCount, len(user.Contacts))
	return successCount > 0
}

// 为所有用户发送消息
func sendMessagesForAllUsers() {
	fmt.Println("开始为所有用户执行续火花操作")
	for i, user := range config.Users {
		fmt.Printf("\n===== 处理用户 %d: %s =====\n", i+1, user.Name)
		sendMessagesForUser(user)

		// 避免操作过于频繁
		if i < len(config.Users)-1 {
			time.Sleep(30 * time.Second)
		}
	}
}

// 显示菜单
func showMenu() {
	fmt.Println("\n抖音自动续火花工具")
	fmt.Println("1. 立即为当前用户执行续火花")
	fmt.Println("2. 立即为所有用户执行续火花")
	fmt.Println("3. 列出所有用户")
	fmt.Println("4. 切换用户")
	fmt.Println("5. 添加新用户")
	fmt.Println("6. 启动定时任务")
	fmt.Println("0. 退出程序")
	fmt.Print("请选择操作: ")
}

func main() {
	for {
		showMenu()
		var choice int
		fmt.Scan(&choice)

		switch choice {
		case 1:
			if len(config.Users) == 0 {
				fmt.Println("没有配置用户")
				continue
			}
			user := config.Users[config.ActiveUserIndex]
			sendMessagesForUser(user)

		case 2:
			if len(config.Users) == 0 {
				fmt.Println("没有配置用户")
				continue
			}
			sendMessagesForAllUsers()

		case 3:
			fmt.Println("\n用户列表:")
			for i, user := range config.Users {
				active := ""
				if i == config.ActiveUserIndex {
					active = " [当前活跃]"
				}
				fmt.Printf("%d. %s%s\n", i, user.Name, active)
				fmt.Printf("   联系人: %v\n", user.Contacts)
				fmt.Printf("   消息: %s\n", user.Message)
			}

		case 4:
			if len(config.Users) == 0 {
				fmt.Println("没有配置用户")
				continue
			}
			var index int
			fmt.Print("请输入要切换的用户索引: ")
			fmt.Scan(&index)
			if index >= 0 && index < len(config.Users) {
				config.ActiveUserIndex = index
				saveConfig()
				fmt.Printf("已切换到用户: %s\n", config.Users[index].Name)
			} else {
				fmt.Println("无效的用户索引")
			}

		case 5:
			var name, message string
			var contactsStr string

			fmt.Print("请输入用户名: ")
			fmt.Scan(&name)
			fmt.Print("请输入联系人(用逗号分隔): ")
			fmt.Scan(&contactsStr)
			fmt.Print("请输入发送消息: ")
			fmt.Scan(&message)

			// 解析联系人
			contacts := strings.Split(contactsStr, ",")
			for i, c := range contacts {
				contacts[i] = strings.TrimSpace(c)
			}

			newUser := UserConfig{
				Name:       name,
				Contacts:   contacts,
				Message:    message,
				CookiePath: fmt.Sprintf("douyin_cookies_%s.txt", name),
			}

			config.Users = append(config.Users, newUser)
			config.ActiveUserIndex = len(config.Users) - 1
			saveConfig()
			fmt.Printf("已添加新用户: %s\n", name)

		case 6:
			fmt.Printf("定时任务已启动，将在每天 %s 执行\n", config.SendTime)
			fmt.Println("按Ctrl+C退出")

			// 解析时间
			t, err := time.Parse("15:04", config.SendTime)
			if err != nil {
				fmt.Printf("时间格式错误: %v\n", err)
				continue
			}

			// 定时任务逻辑
			for {
				now := time.Now()
				next := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())

				if now.After(next) {
					next = next.Add(24 * time.Hour)
				}

				duration := next.Sub(now)
				fmt.Printf("距离下次执行还有 %v\n", duration)
				time.Sleep(duration)

				// 执行任务
				sendMessagesForAllUsers()
			}

		case 0:
			fmt.Println("程序退出")
			return

		default:
			fmt.Println("无效的选择")
		}
	}
}
