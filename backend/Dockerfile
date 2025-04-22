FROM golang:1.23-bullseye

# 安装必要的编译工具
RUN apt-get update && apt-get install -y \
    gcc-aarch64-linux-gnu \
    g++-aarch64-linux-gnu \
    build-essential \
    pkg-config \
    git \
    wget \
    make \
    cmake \
    libx11-dev \
    libxext-dev \
    libffi-dev \
    zlib1g-dev \
    libjpeg-dev \
    libpng-dev \
    libtiff-dev \
    libfreetype6-dev \
    unzip \
    && rm -rf /var/lib/apt/lists/*

# 创建工作目录
WORKDIR /build

# 下载并编译 MuPDF (针对 aarch64 架构)
RUN git clone --recursive https://github.com/ArtifexSoftware/mupdf.git && \
    cd mupdf && \
    git submodule update --init --recursive && \
    make HAVE_X11=no HAVE_GLUT=no HAVE_PTHREAD=yes \
    CC=aarch64-linux-gnu-gcc CXX=aarch64-linux-gnu-g++ \
    build=release OS=Linux ARCH=arm64 XCFLAGS="-fPIC" \
    USE_SYSTEM_LIBS=no USE_SYSTEM_FREETYPE=no USE_SYSTEM_HARFBUZZ=no \
    USE_SYSTEM_JBIG2DEC=no USE_SYSTEM_JPEGXR=no USE_SYSTEM_LCMS2=no \
    USE_SYSTEM_LIBJPEG=no USE_SYSTEM_MUJS=no USE_SYSTEM_OPENJPEG=no \
    USE_SYSTEM_ZLIB=no USE_SYSTEM_CURL=no \
    libs

# 将编译好的库复制到一个位置以便后续使用
RUN mkdir -p /usr/local/aarch64-linux-gnu/lib && \
    cp mupdf/build/release/libmupdf.a /usr/local/aarch64-linux-gnu/lib/ && \
    cp -r mupdf/include /usr/local/aarch64-linux-gnu/

# 设置 Go 交叉编译环境变量
ENV CGO_ENABLED=1
ENV GOOS=linux
ENV GOARCH=arm64
ENV CC=aarch64-linux-gnu-gcc
ENV CXX=aarch64-linux-gnu-g++
ENV CGO_CFLAGS="-I/usr/local/aarch64-linux-gnu/include"
ENV CGO_LDFLAGS="-L/usr/local/aarch64-linux-gnu/lib -lmupdf -lm -lpthread -static-libgcc"

# 设置工作目录
WORKDIR /go/src/app