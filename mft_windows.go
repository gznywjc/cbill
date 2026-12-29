package main

import (
	"errors"
	"fmt"
	"io"
	"sort"
	"syscall"
	"time"
)

// 按位置读盘
type volume syscall.Handle

func (v volume) ReadAt(b []byte, at int64) (int, error) {
	done := 0
	for done < len(b) {
		o := syscall.Overlapped{Offset: uint32(at), OffsetHigh: uint32(at >> 32)}
		var n uint32
		if err := syscall.ReadFile(syscall.Handle(v), b[done:], &n, &o); err != nil {
			return done, err
		}
		if n == 0 {
			return done, io.ErrUnexpectedEOF
		}
		done, at = done+int(n), at+int64(n)
	}
	return done, nil
}

func quickScan(drive string, st *scanStat) (*Ledger, error) {
	const sequential = 0x08000000
	h, err := syscall.CreateFile(u16(`\\.\`+drive), syscall.GENERIC_READ, 3, nil, syscall.OPEN_EXISTING, sequential, 0)
	if err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(h)
	led, err := scanMFT(volume(h), drive, func(n int) { st.files.Store(int64(n)) })
	if err != nil {
		return nil, err
	}
	st.files.Store(int64(led.files))
	st.bytes = 0
	for _, n := range led.totals {
		st.bytes += n
	}
	// 和系统说的已用空间差得离谱，说明哪里读错了
	free, err := freeBytes(drive + `\`)
	if err != nil {
		return nil, err
	}
	// 东西很少的盘，系统自己的总目录和日志就占了一大半，差出 2 GB 以内不算
	if used := totalBytes(drive+`\`) - free; st.bytes < used*3/4 && used-st.bytes > 2<<30 || st.bytes > used+used/50+1<<30 {
		return nil, fmt.Errorf("合计 %s，系统说用了 %s", Plain(st.bytes), Plain(used))
	}
	return led, nil
}

// 第一次清点：先试快的，不行再一个个文件夹看
func (b *book) count() (*Ledger, error) {
	from := b.j.next
	led, err := quickScan(b.v, &b.st)
	if err != nil {
		b.how = fmt.Sprintf("一个个文件夹看的（快的办法没成：%v）", err)
		b.st.files.Store(0)
		b.st.bytes = 0
		return scan(b.v+`\`, b.v, &b.st)
	}
	b.how = "直接读的总目录"
	// 刚刚改过的，系统可能还没写回总目录。从变更日志里往回多看一段，把这些重新问一遍大小
	const page = 4096 // 日志每页开头一定是一条完整的记录
	if back := (from - 8<<20) &^ (page - 1); back > b.j.first {
		b.j.next = back
	} else {
		b.j.next = b.j.first
	}
	back := b.j.next
	if _, err := b.j.read(1); err != nil {
		b.j.next = from
	} else {
		b.j.next = back
	}
	return led, nil
}

// 两种办法各清点一遍，比比差在哪（-compare，只在开发时用）
func compareScans(drive string) error {
	enablePrivileges("SeBackupPrivilege")
	var a, b scanStat
	t := time.Now()
	x, err := quickScan(drive, &a)
	if err != nil {
		return err
	}
	t1 := time.Since(t)
	t = time.Now()
	y, err := scan(drive+`\`, drive, &b)
	if err != nil {
		return err
	}
	fmt.Printf("读总目录 %s：%d 个文件，%d 个文件夹，%s\n一个个看 %s：%d 个文件，%d 个文件夹，%s，读不到 %d 处\n", t1.Round(time.Millisecond), x.files, x.DirCount(), Plain(a.bytes), time.Since(t).Round(time.Millisecond), y.files, y.DirCount(), Plain(b.bytes), b.denied)
	free, _ := freeBytes(drive + `\`)
	fmt.Printf("系统说用了 %s\n", Plain(totalBytes(drive+`\`)-free))
	j, err := openJournal(drive)
	if err != nil {
		return err
	}
	n, off := 0, int64(0)
	asked, likeX, likeY, neither := 0, 0, 0, int64(0)
	for i := uint64(0); i < uint64(max(len(x.slot), len(y.slot))); i++ {
		if p, q := x.Get(i), y.Get(i); p != q {
			n++
			off += abs(p - q)
			if n%7 == 0 && asked < 20000 { // 抽一些当场问系统，看哪边说得对
				if s, exists, ok := j.Stat(i); ok && exists {
					asked++
					switch s -= s % unit; s {
					case p:
						likeX++
					case q:
						likeY++
					default:
						neither += abs(s - p)
					}
				}
			}
		}
	}
	fmt.Printf("大小不同的文件 %d 个，相差合计 %s\n", n, Plain(off))
	fmt.Printf("抽查 %d 个：和读总目录一样 %d，和一个个看一样 %d，都不一样的合计差 %s\n", asked, likeX, likeY, Plain(neither))
	type gap struct {
		b    string
		p, q int64
	}
	var l []gap
	for k, p := range x.totals {
		if q := y.totals[k]; p != q {
			l = append(l, gap{k, p, q})
		}
	}
	for k, q := range y.totals {
		if _, ok := x.totals[k]; !ok && q != 0 {
			l = append(l, gap{k, 0, q})
		}
	}
	sort.Slice(l, func(i, j int) bool { return abs(l[i].p-l[i].q) > abs(l[j].p-l[j].q) })
	for _, g := range l[:min(25, len(l))] {
		fmt.Printf("%12s  %12s  %s\n", Plain(g.p), Plain(g.q), g.b)
	}
	if x.DirCount() < y.DirCount()*99/100 || likeX < asked*9/10 {
		return errors.New("差得太多")
	}
	return nil
}
