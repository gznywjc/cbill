package main

import (
	"encoding/xml"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
)

// 开机启动：用系统的计划任务，登录后半分钟以管理员身份启动，不会每次弹确认。
// 只有用户自己打开开关才会创建；关掉就删除。只指向装好的那一份，不指向下载文件夹里的，见 setup_windows.go。

const taskName = "C 盘账本"

func schtasks(args ...string) (string, error) {
	c := exec.Command(filepath.Join(sysDir(), "schtasks.exe"), args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	b, err := c.CombinedOutput()
	return string(b), err
}

func autoOn() bool {
	_, err := schtasks("/query", "/tn", taskName)
	return err == nil
}

// 计划任务现在运行的是哪个程序；没有这个任务就返回空
func taskExe() string {
	b, err := os.ReadFile(filepath.Join(sysDir(), "Tasks", taskName))
	if err != nil {
		return ""
	}
	if len(b) > 2 && b[0] == 0xff && b[1] == 0xfe {
		return taskCommand(utf16At(b[2:]))
	}
	return taskCommand(string(b))
}

func taskXML(user, exe string) string {
	esc := func(s string) string { var b strings.Builder; xml.EscapeText(&b, []byte(s)); return b.String() }
	return `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
<RegistrationInfo><Description>登录后在后台记录 C 盘空间变化。可以在 C 盘账本里关掉。</Description></RegistrationInfo>
<Triggers><LogonTrigger><Enabled>true</Enabled><UserId>` + esc(user) + `</UserId><Delay>PT30S</Delay></LogonTrigger></Triggers>
<Principals><Principal id="A"><UserId>` + esc(user) + `</UserId><LogonType>InteractiveToken</LogonType><RunLevel>HighestAvailable</RunLevel></Principal></Principals>
<Settings><MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy><DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries><StopIfGoingOnBatteries>false</StopIfGoingOnBatteries><ExecutionTimeLimit>PT0S</ExecutionTimeLimit><Priority>7</Priority></Settings>
<Actions Context="A"><Exec><Command>` + esc(exe) + `</Command><Arguments>-background</Arguments></Exec></Actions>
</Task>`
}

func setAuto(on bool, exe string) error {
	if !on {
		if out, err := schtasks("/delete", "/tn", taskName, "/f"); err != nil && autoOn() {
			return errors.New(strings.TrimSpace(out))
		}
		return nil
	}
	f, err := os.CreateTemp(filepath.Dir(exe), "task*.xml") // 和程序放在一起：放临时文件夹的话，别的程序能抢在前面改掉
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	raw := []byte{0xff, 0xfe}
	for _, c := range utf16.Encode([]rune(taskXML(os.Getenv("USERDOMAIN")+`\`+os.Getenv("USERNAME"), exe))) {
		raw = append(raw, byte(c), byte(c>>8))
	}
	f.Write(raw)
	f.Close()
	if out, err := schtasks("/create", "/tn", taskName, "/xml", f.Name(), "/f"); err != nil {
		return errors.New(trf("计划任务没建成：%s", strings.TrimSpace(out)))
	}
	return nil
}
