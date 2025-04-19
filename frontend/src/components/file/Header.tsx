import {Button} from "@/components/ui/button";
import {ArrowLeft} from "lucide-react";
import {useNavigate} from "react-router-dom";

interface HeaderProps {
    title: string;
    onBack?: () => void;
}

export function Header({title, onBack}: HeaderProps) {
    const navigate = useNavigate();

    const handleBack = () => {
        if (onBack) {
            onBack();
        } else {
            navigate("/");
        }
    };

    return (
        <div className="sticky top-0 z-9999 bg-white p-4 border-b">
            <div className="flex items-center px-4">
                <div className="flex-none">
                    <Button
                        variant="ghost"
                        size="sm"
                        className="text-gray-600 hover:text-gray-800"
                        onClick={handleBack}
                    >
                        <ArrowLeft className="h-5 w-5"/>
                    </Button>
                </div>
                <div className="flex-grow">
                    <h1 className="text-2xl font-bold text-center">
                        {title}
                    </h1>
                </div>
                <div className="flex-none w-10">
                    {/* 这是为了平衡左侧按钮宽度，保持标题居中 */}
                </div>
            </div>
        </div>
    );
}