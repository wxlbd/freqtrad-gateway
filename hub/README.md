# Hub

## 模块定位
Hub 是仓库根目录下的独立子应用，不与 Freqtrade Python 主仓库合并为同一个运行时。
它通过 `go.work` 纳入当前仓库的 Go workspace，便于在本地单独开发和启动。

## 本地启动
本地启动入口位于 `hub/` 目录下的独立应用入口，由该目录中的启动命令负责。
`user_data/` 仅供 data-worker 以只读方式挂载，用于共享运行数据，不作为 Hub 的代码依赖目录。

## 与 Freqtrade Python 仓库的关系
Hub 与 Freqtrade Python 仓库保持目录级协作关系，但不共享 Python 依赖。
两者在本地可以共用同一仓库工作区，但依赖管理、构建和运行时边界彼此独立。
