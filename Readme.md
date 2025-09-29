## sls_loki_proxy
用于mock阿里云sls的接口, 转发到私有的loki+grafana日志系统


## Start
```shell
# 配置启动的环境变量, 暂不支持cmd直接配置
export LOKI_ADDR="http://localhost:3100"
export HTTP_ADDR=":3500"
go build -o main && ./main
```