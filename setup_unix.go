//go:build !windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// 安装和卸载自己。放哪、怎么登记，两个系统不一样，见 setup_darwin.go、setup_linux.go

type unixSetup struct{ a *App }

func (s *unixSetup) State() SetupState {
	at := homePath()
	st := SetupState{Can: at != "", Path: inner(at)}
	if at == "" {
		return SetupState{}
	}
	me := selfPath()
	st.Here = me == at
	if _, err := os.Stat(at); err == nil {
		st.Installed = true
		if st.Version = version; !st.Here {
			o, _ := ask(5*time.Second, exeIn(at), "-version")
			st.Version = strings.TrimSpace(o)
		}
	}
	return st
}

func (s *unixSetup) Install(desktop bool) error { return s.put(false) }

func (s *unixSetup) InstallAuto(desktop bool) error { return s.put(true) }

func (s *unixSetup) put(auto bool) error {
	at, me := homePath(), selfPath()
	if at == "" || me == "" {
		return errors.New(tr("这里装不了"))
	}
	if me != at {
		if err := placeSelf(me, at); err != nil {
			return err
		}
	}
	if auto || autoOn() {
		if err := setAuto(true, at); err != nil {
			return err
		}
	}
	if me != at {
		go s.handOver(exeIn(at))
	}
	return nil
}

// 换成装好的那一份来跑：先存盘退出，它再打开
func (s *unixSetup) handOver(exe string) {
	time.Sleep(700 * time.Millisecond) // 让页面先收到“装好了”
	if reopen(exe) == nil {
		s.a.Quit()
	}
}

func (s *unixSetup) Remove(keep bool) error {
	st := s.State()
	if !st.Installed {
		return errors.New(tr("还没有安装"))
	}
	if err := takeAway(homePath()); err != nil { // 没输密码就算没卸，开机启动也先留着
		return err
	}
	setAuto(false, "")
	go func() {
		time.Sleep(700 * time.Millisecond)
		s.a.quit.Do(func() {
			os.Remove(sockPath())
			if keep {
				s.a.save()
			}
			if !keep {
				forgetKey()
				if d := dataDir(); strings.EqualFold(filepath.Base(d), "cbill") {
					os.RemoveAll(d)
				}
			}
			uiQuit()
		})
	}()
	return nil
}
