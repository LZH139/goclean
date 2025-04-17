import {createFileTree} from "@/pages/untils/utils.tsx";

export const DirectoryTree = ({paths}: { paths: string[] }) => {
    const treeDisplay = createFileTree(paths);

    return (
        <div className="text-gray-600 text-xs font-mono whitespace-pre">
            {treeDisplay}
        </div>
    );
};
