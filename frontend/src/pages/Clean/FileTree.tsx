import {Header} from "@/components/file/Header.tsx";
import FileTreeComponent from "@/components/file/Tree.tsx";

export default function FileTreePage() {

    return (

        <div className="min-h-screen flex flex-col">
            {/* Header */}
            <Header title={"File Tree"}/>


            <FileTreeComponent/>
        </div>
    );
}