import {useState, useEffect} from 'react';

export const DirectoryTree = ({paths}: { paths: string[] }) => {
    const [tree, setTree] = useState<TreeNode[]>([]);
    const [isLoading, setIsLoading] = useState<boolean>(true);

    useEffect(() => {
        setIsLoading(true);
        const result = createFileTree(paths);
        setTree(result);
        setIsLoading(false);
    }, [paths]);

    return (
        <div className="text-gray-600 text-xs font-mono whitespace-pre">
            {isLoading ? (
                <div className="flex items-center justify-center p-4">
                    <div className="animate-spin rounded-full h-6 w-6 border-b-2 border-gray-600"></div>
                    <span className="ml-2">Loading directory tree...</span>
                </div>
            ) : (
                <TreeNodeComponent nodes={tree} prefix=""/>
            )}
        </div>
    );
};

// Component to recursively render tree nodes
const TreeNodeComponent = ({nodes, prefix}: { nodes: TreeNode[]; prefix: string }) => {
    return (
        <>
            {nodes.map((node, index) => {
                const isLast = index === nodes.length - 1;
                const connector = isLast ? '└── ' : '├── ';
                const newPrefix = prefix + (isLast ? '    ' : '│   ');

                return (
                    <div key={node.name}>
                        <div>
                            {prefix}
                            {connector}
                            <span
                                className="inline-block cursor-pointer hover:scale-105 transition-all duration-150"
                            >
                                {node.name}
                            </span>
                        </div>
                        {node.children.length > 0 && (
                            <TreeNodeComponent nodes={node.children} prefix={newPrefix}/>
                        )}
                    </div>
                );
            })}
        </>
    );
};

// Define tree node interface for the component
interface TreeNode {
    name: string;
    children: TreeNode[];
}

export function createFileTree(paths: string[]): TreeNode[] {
    // Internal tree node interface for building the tree
    interface InternalTreeNode {
        name: string;
        children: Map<string, InternalTreeNode>;
    }

    // Create root node
    const root: InternalTreeNode = {name: '', children: new Map()};

    // Build tree structure
    for (const path of paths) {
        const parts = path.split('/').filter(part => part && part !== 'Users' && part !== 'me');
        let currentNode = root;

        for (const part of parts) {
            if (!currentNode.children.has(part)) {
                currentNode.children.set(part, {
                    name: part,
                    children: new Map(),
                });
            }
            currentNode = currentNode.children.get(part)!;
        }
    }

    // Convert internal tree to component-friendly format
    function convertToTreeNode(node: InternalTreeNode): TreeNode[] {
        const children = Array.from(node.children.values())
            .map(child => ({
                name: child.name,
                children: convertToTreeNode(child),
            }))
            .sort((a, b) => a.name.localeCompare(b.name)); // Optional: sort for consistent display
        return children;
    }

    return convertToTreeNode(root);
}
