import {Tree, NodeRendererProps} from "react-arborist";
import {FaFolder, FaFolderOpen, FaRegFile} from "react-icons/fa6";

type TreeNode = {
    id: string;
    name: string;
    children?: TreeNode[];
};

const exampleData: TreeNode[] = [
    {
        id: "1",
        name: "项目文档",
        children: [
            {id: "1-1", name: "需求文档.pdf"},
            {id: "1-2", name: "设计稿.sketch"},
            {
                id: "1-3",
                name: "开发文档",
                children: [
                    {id: "1-3-1", name: "API文档.md"},
                    {id: "1-3-2", name: "数据库设计.sql"}
                ]
            }
        ]
    },
    {
        id: "2",
        name: "个人文件",
        children: [
            {id: "2-1", name: "简历.pdf"},
            {id: "2-2", name: "学习笔记"}
        ]
    }
];

function Node({node, style}: NodeRendererProps<TreeNode>) {
    const isFolder = node.isInternal;
    const Icon = isFolder
        ? (node.isOpen ? FaFolderOpen : FaFolder)
        : FaRegFile;

    return (
        <div
            style={style}
            className={`
        flex items-center px-2 py-1 
        hover:bg-gray-50 transition-colors cursor-pointer
        ${node.state.isSelected ? 'bg-blue-50' : ''}
      `}
            onClick={() => node.isInternal && node.toggle()}
        >
            <div className="flex items-center gap-2 w-full">
                <Icon className={
                    `shrink-0 text-sm ${
                        isFolder ? 'text-blue-500' : 'text-gray-500'
                    }`
                }/>
                <span className="text-sm text-gray-800 truncate">
          {node.data.name}
        </span>
            </div>
        </div>
    );
}

export default function FileTreeComponent() {
    return (
        <div className="p-3 bg-white w-[80%] mx-auto">
            <Tree<TreeNode>
                initialData={exampleData}
                width={300}
                height={500}
                rowHeight={32}
                indent={24}
                renderCursor={() => null}
            >
                {Node}
            </Tree>
        </div>
    );
}