DocForge 单据坊使用说明
========================

一、一体化安装包（DocForge-版本-windows-x64.exe）
--------------------------------------------------
1. 安装后会自动安装并启动两个 Windows 服务（开机自启）：
   - DocForgeMySQL  ：内嵌 MySQL（仅监听 127.0.0.1:3310）
   - DocForgeServer ：DocForge 服务端（监听 0.0.0.0:8090）
2. 同一台电脑可直接打开桌面客户端，服务器地址填写：
       http://127.0.0.1:8090
3. 局域网其他电脑安装「客户端安装包」后，服务器地址填写：
       http://<服务器局域网IP>:8090
4. 默认管理员账号：admin　初始密码：Admin@12345
   首次登录后请立即修改密码。

二、仅客户端安装包（DocForge-Client-版本-windows-x64.exe）
----------------------------------------------------------
只包含桌面客户端（DocForge.exe 与运行库），不包含服务端、MySQL 或服务。
请在登录页填写局域网服务端的地址（例如 http://192.168.1.10:8090）。

三、数据与目录（一体化安装）
----------------------------
安装目录默认在 C:\Program Files\DocForge
  data\files      上传的 Logo / 印章 / 签名等文件
  data\pdf-cache  渲染缓存（可清理）
  data\archive    已确认单据的归档 PDF
  data\backups    自动/手动备份 ZIP（数据库导出 + 上传文件）
  data\mysql      内嵌 MySQL 数据文件
  logs\           服务日志（DocForgeServer.*.log、mysql-error.log）
  etc\config.yaml 服务端配置（升级会保留）

四、打印
--------
- 单据预览 PDF 由服务端（本机 Chrome/Edge）生成，客户端用内置 PDF 预览查看。
- 安装目录 bin\SumatraPDF.exe 作为本机打印引擎；许可证见 share\SumatraPDF-LICENSE.txt（GPLv3）。
- 针式打印机请使用厂商原生驱动，并在「打印服务器属性 → 纸张规格」中创建 241×140 等纸张规格。

五、系统要求
------------
- Windows 10 x64 及以上
- WebView2 Runtime（Windows 11 已内置；Windows 10 若缺失请安装 Microsoft Edge WebView2 Runtime）
- 服务端 PDF 渲染需要本机已安装 Chrome 或 Edge（Windows 10/11 通常自带 Edge）
