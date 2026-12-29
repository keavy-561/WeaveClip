# sidecar 二进制目录

由 `scripts/build-sidecar.sh` 生成，文件名必须是 `weaveclip-server-<target-triple>[.exe]`
（Tauri `bundle.externalBin` 约定，打包时会去掉三元组后缀）。不要提交二进制文件。
