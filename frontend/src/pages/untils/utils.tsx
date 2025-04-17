export function createFileTree(paths: string[]): string {
    // 定义树节点接口
    interface TreeNode {
        name: string;
        children: Map<string, TreeNode>;
    }

    // 创建根节点
    const root: TreeNode = {name: '', children: new Map()};

    // 构建树结构
    for (const path of paths) {
        // 分割路径，移除空字符串
        const parts = path.split('/').filter(part => part && part !== 'Users' && part !== 'me');
        let currentNode = root;

        for (const part of parts) {
            if (!currentNode.children.has(part)) {
                currentNode.children.set(part, {
                    name: part,
                    children: new Map()
                });
            }
            currentNode = currentNode.children.get(part)!;
        }
    }

    // 递归生成树形字符串
    function buildTree(node: TreeNode, prefix: string = '', depth: number = 0): string {
        const children = Array.from(node.children.values());
        let result = '';

        children.forEach((child, index) => {
            const isLast = index === children.length - 1;
            const connector = isLast ? '└── ' : '├── ';
            result += `${prefix}${connector}${child.name}\n`;

            // 计算下一级的缩进
            const newPrefix = prefix + (isLast ? '    ' : '│   ');
            result += buildTree(child, newPrefix, depth + 1);
        });

        return result;
    }

    return buildTree(root).trim();
}


export function formatFileSize(sizeInBytes: number) {
    const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB'];
    let size = sizeInBytes;
    let unitIndex = 0;

    while (size >= 1024 && unitIndex < units.length - 1) {
        size /= 1024;
        unitIndex++;
    }

    // Round to 1 decimal place for units higher than bytes
    return unitIndex === 0
        ? `${Math.round(size)} ${units[unitIndex]}`
        : `${Math.round(size * 10) / 10} ${units[unitIndex]}`;
}