package core

import (
	"archive/tar"
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"cicd/internal/model"
	"cicd/internal/util"
)

// workspacePath 把用户填写的相对路径解析为构建工作区内的绝对路径。
// 绝对路径、.. 越界以及指向工作区外的符号链接一律拒绝。
func workspacePath(ws, rel string) (string, error) {
	rel = strings.TrimSpace(rel)
	if rel == "" {
		return "", fmt.Errorf("路径不能为空")
	}
	if filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" {
		return "", fmt.Errorf("路径必须是构建目录下的相对路径")
	}
	cleaned := filepath.Clean(rel)
	if cleaned == "." {
		return "", fmt.Errorf("路径不能是构建目录本身")
	}
	if cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("路径不能超出构建目录")
	}
	full := filepath.Join(ws, cleaned)
	if err := ensureInsideWorkspace(ws, full); err != nil {
		return "", err
	}
	return full, nil
}

func ensureInsideWorkspace(ws, p string) error {
	sep := string(filepath.Separator)
	rel, err := filepath.Rel(ws, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+sep) {
		return fmt.Errorf("路径不能超出构建目录")
	}
	check := func(target string) error {
		resolved, err := filepath.EvalSymlinks(target)
		if err != nil {
			return nil // 目标尚不存在（如待创建的 zip），只做词法校验
		}
		wsResolved, err := filepath.EvalSymlinks(ws)
		if err != nil {
			wsResolved = ws
		}
		r, err := filepath.Rel(wsResolved, resolved)
		if err != nil || r == ".." || strings.HasPrefix(r, ".."+sep) {
			return fmt.Errorf("路径通过符号链接超出构建目录")
		}
		return nil
	}
	if err := check(p); err != nil {
		return err
	}
	return check(filepath.Dir(p))
}

// createZipArchive 把 src 目录打包到 dst，压缩包本身位于构建工作区内。
func createZipArchive(src, dst string, log func(string)) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return 0, err
	}
	out, err := os.Create(dst)
	if err != nil {
		return 0, err
	}
	zw := zip.NewWriter(out)
	base := filepath.Base(src)
	count := 0
	err = filepath.Walk(src, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		name := base
		if rel != "." {
			name = filepath.ToSlash(filepath.Join(base, rel))
		}
		if info.IsDir() {
			name += "/"
		}
		hdr, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		hdr.Name = name
		if info.Mode().IsRegular() {
			hdr.Method = zip.Deflate
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(w, f)
		closeErr := f.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		count++
		return nil
	})
	if err != nil {
		_ = zw.Close()
		_ = out.Close()
		return 0, err
	}
	if err := zw.Close(); err != nil {
		_ = out.Close()
		return 0, err
	}
	if err := out.Close(); err != nil {
		return 0, err
	}
	st, err := os.Stat(dst)
	if err != nil {
		return 0, err
	}
	log(fmt.Sprintf("打包完成: %s（%d 个文件，%.2f KB）", dst, count, float64(st.Size())/1024))
	return st.Size(), nil
}

// tarStream 把文件或目录流式打成 tar，供 SSH stdin 传输。
func tarStream(src string, info os.FileInfo) io.Reader {
	pr, pw := io.Pipe()
	go func() {
		tw := tar.NewWriter(pw)
		base := filepath.Base(src)
		writeEntry := func(path string, fi os.FileInfo, name string) error {
			link := ""
			if fi.Mode()&os.ModeSymlink != 0 {
				link, _ = os.Readlink(path)
			}
			hdr, err := tar.FileInfoHeader(fi, link)
			if err != nil {
				return err
			}
			hdr.Name = name
			if err := tw.WriteHeader(hdr); err != nil {
				return err
			}
			if !fi.Mode().IsRegular() {
				return nil
			}
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(tw, f)
			closeErr := f.Close()
			if copyErr != nil {
				return copyErr
			}
			return closeErr
		}

		var err error
		if info.IsDir() {
			err = filepath.Walk(src, func(path string, fi os.FileInfo, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				rel, e := filepath.Rel(src, path)
				if e != nil {
					return e
				}
				name := base
				if rel != "." {
					name = filepath.ToSlash(filepath.Join(base, rel))
				}
				if fi.IsDir() && !strings.HasSuffix(name, "/") {
					name += "/"
				}
				return writeEntry(path, fi, name)
			})
		} else {
			err = writeEntry(src, info, base)
		}
		if err != nil {
			_ = tw.Close()
			_ = pw.CloseWithError(err)
			return
		}
		if err := tw.Close(); err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		_ = pw.Close()
	}()
	return pr
}

// runSSHWithStdin 执行远程命令并把 stdin 流发送给远端，输出实时写入日志。
func runSSHWithStdin(ctx context.Context, client *ssh.Client, script string, stdin io.Reader, log func(string), timeout time.Duration) error {
	session, err := client.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()
	lw := newStreamLogWriter(log)
	defer lw.Close()
	session.Stdout = lw
	session.Stderr = lw
	if stdin != nil {
		session.Stdin = stdin
		if rc, ok := stdin.(io.ReadCloser); ok {
			defer rc.Close()
		}
	}

	done := make(chan error, 1)
	go func() { done <- session.Run(script) }()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case err := <-done:
		lw.Close()
		return err
	case <-ctx.Done():
		_ = session.Close()
		_ = client.Close()
		<-done
		lw.Close()
		return ctx.Err()
	case <-timer.C:
		_ = session.Close()
		_ = client.Close()
		<-done
		lw.Close()
		return fmt.Errorf("远程传输超时 (%s)", timeout)
	}
}

func stepTimeout(sec int) time.Duration {
	if sec <= 0 {
		sec = 30
	}
	if sec > 300 {
		sec = 300
	}
	return time.Duration(sec) * time.Second
}

// runZipArchive 在构建目录内打包指定目录，并可把 zip 上传到远程服务器解压。
func (e *Engine) runZipArchive(ctx context.Context, step model.Step, p *model.Project, ws string, log func(string)) error {
	srcFull, err := workspacePath(ws, step.SourcePath)
	if err != nil {
		return err
	}
	info, err := os.Stat(srcFull)
	if err != nil {
		return fmt.Errorf("读取源目录失败: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("打包步骤的源路径必须是构建目录下的文件夹")
	}

	arcRel := strings.TrimSpace(step.ArchivePath)
	if arcRel == "" {
		arcRel = filepath.Base(srcFull) + ".zip"
	}
	arcFull, err := workspacePath(ws, arcRel)
	if err != nil {
		return err
	}
	srcRel, _ := filepath.Rel(ws, srcFull)
	relArc, _ := filepath.Rel(ws, arcFull)
	if relArc == srcRel || strings.HasPrefix(relArc, srcRel+string(filepath.Separator)) {
		return fmt.Errorf("压缩包不能放在被打包目录内，请修改压缩包路径")
	}

	log("打包目录: " + step.SourcePath)
	if _, err := createZipArchive(srcFull, arcFull, log); err != nil {
		return fmt.Errorf("创建压缩包失败: %w", err)
	}
	log("压缩包已保存在构建目录: " + arcRel)

	remoteDir := strings.TrimSpace(step.RemotePath)
	if remoteDir == "" {
		return nil
	}

	servers, err := e.Store.ListServers(p.ID)
	if err != nil {
		return err
	}
	targets := selectEnabledServers(servers, step.ServerIDs)
	if len(targets) == 0 {
		return fmt.Errorf("没有匹配的可上传服务器（未配置、已停用，或所选服务器不属于该项目）")
	}
	for _, s := range targets {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		log(fmt.Sprintf("上传并解压到服务器 %s: %s", s.Name, remoteDir))
		client, err := e.Deploy.sshClient(p, s)
		if err != nil {
			return err
		}
		tmpZip := "/tmp/easycicd-" + util.Token() + ".zip"
		script := fmt.Sprintf("mkdir -p %s && cat > %s && unzip -o -q %s -d %s && rm -f %s",
			shQuote(remoteDir), shQuote(tmpZip), shQuote(tmpZip), shQuote(remoteDir), shQuote(tmpZip))
		f, err := os.Open(arcFull)
		if err != nil {
			client.Close()
			return err
		}
		err = runSSHWithStdin(ctx, client, script, f, log, stepTimeout(step.Timeout))
		_ = f.Close()
		client.Close()
		if err != nil {
			return fmt.Errorf("服务器 %s 上传/解压失败: %w", s.Name, err)
		}
		log("服务器 " + s.Name + " 解压完成")
	}
	return nil
}

// runTransferFiles 把构建目录内的文件或目录发送到远程服务器指定目录。
func (e *Engine) runTransferFiles(ctx context.Context, step model.Step, p *model.Project, ws string, log func(string)) error {
	remoteDir := strings.TrimSpace(step.RemotePath)
	if remoteDir == "" {
		return fmt.Errorf("请填写远程目标目录")
	}
	srcFull, err := workspacePath(ws, step.SourcePath)
	if err != nil {
		return err
	}
	info, err := os.Stat(srcFull)
	if err != nil {
		return fmt.Errorf("读取源路径失败: %w", err)
	}
	servers, err := e.Store.ListServers(p.ID)
	if err != nil {
		return err
	}
	targets := selectEnabledServers(servers, step.ServerIDs)
	if len(targets) == 0 {
		return fmt.Errorf("没有匹配的可传输服务器（未配置、已停用，或所选服务器不属于该项目）")
	}

	kind := "文件"
	if info.IsDir() {
		kind = "文件夹"
	}
	log(fmt.Sprintf("传输%s %s → 远程目录 %s", kind, step.SourcePath, remoteDir))
	script := fmt.Sprintf("mkdir -p %s && tar -xf - -C %s", shQuote(remoteDir), shQuote(remoteDir))
	for _, s := range targets {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		client, err := e.Deploy.sshClient(p, s)
		if err != nil {
			return err
		}
		err = runSSHWithStdin(ctx, client, script, tarStream(srcFull, info), log, stepTimeout(step.Timeout))
		client.Close()
		if err != nil {
			return fmt.Errorf("服务器 %s 传输失败: %w", s.Name, err)
		}
		log("服务器 " + s.Name + " 传输完成")
	}
	return nil
}
