# 使用 Debian Bookworm（确保 GLIBC 2.36 匹配群晖）
FROM debian:bookworm AS builder

# 安装所有依赖（包括 C 库头文件）
RUN apt-get update && apt-get install -y \
    build-essential \
    golang \
    pkg-config \
    libpoppler-dev \
    ffmpeg \
    libavcodec-dev \
    libavformat-dev \
    libswscale-dev \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app
COPY . .

# 设置编译环境变量
ENV CGO_ENABLED=1
ENV GOOS=linux
ENV GOARCH=arm64

# 可选：指定动态库搜索路径
ENV CGO_LDFLAGS="-L/usr/lib -Wl,-rpath=/usr/lib"

# 编译
RUN go build -o goclean_linux .