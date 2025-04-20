import {Button} from "@/components/ui/button";
import {Card, CardContent, CardHeader, CardTitle} from "@/components/ui/card";
import {Copy, FileSearch, FileImage, HardDrive, Trash} from "lucide-react";
import {useNavigate} from "react-router-dom";
import useScanStateStore from "../../stores/scanStore";
import {useEffect} from "react";

const ActionsCard: React.FC = () => {
    const navigate = useNavigate();
    const {isScanning, progress, setScanning, setProgress, reset} = useScanStateStore();

    const startScan = async () => {
        try {
            setScanning(true);
            const response = await fetch("/api/scan", {
                method: "POST",
                headers: {
                    "Content-Type": "application/json",
                },
            });
            const data = await response.json();
            if (data.success) {
                console.log("Scan started");
            } else {
                throw new Error(data.error || "Failed to start scan");
            }
        } catch (error) {
            console.error("Failed to start scan:", error);
            reset();
        }
    };

    // Poll scan status while scanning
    useEffect(() => {
        let interval: NodeJS.Timeout;
        if (isScanning) {
            interval = setInterval(async () => {
                try {
                    const response = await fetch("/api/scan-status");
                    const data = await response.json();
                    const scanData = data.data[0];
                    const {scanning, processed, totalFiles} = scanData;

                    if (totalFiles > 0) {
                        const progressPercent = Math.min((processed / totalFiles) * 100, 100);
                        setProgress(progressPercent);
                    }

                    if (!scanning) {
                        reset();
                    }
                } catch (error) {
                    console.error("Failed to get scan status:", error);
                    reset();
                }
            }, 1000); // Poll every second
        }

        return () => clearInterval(interval);
    }, [isScanning, setProgress, reset]);

    return (
        <Card className="w-full md:w-[30%]">
            <CardHeader>
                <CardTitle>Actions</CardTitle>
            </CardHeader>
            <CardContent className="flex flex-col gap-4">
                <Button
                    className="w-full flex items-center justify-start gap-2 h-12 relative overflow-hidden transition-colors"
                    variant="outline"
                    onClick={startScan}
                    disabled={isScanning}
                >
                    <FileSearch className="h-5 w-5"/>
                    <span>{isScanning ? "Scanning..." : "Scan"}</span>
                    {isScanning && (
                        <div
                            className="absolute inset-0 bg-gray-400 opacity-50 transition-all duration-300"
                            style={{clipPath: `inset(0 ${100 - progress}% 0 0)`}}
                        />
                    )}
                </Button>
                <Button
                    className="w-full flex items-center justify-start gap-2 h-12 hover:bg-gray-100"
                    variant="outline"
                    onClick={() => navigate("/clean-same")}
                >
                    <Copy className="h-5 w-5"/>
                    <span>Clean same files</span>
                </Button>
                <Button
                    className="w-full flex items-center justify-start gap-2 h-12 hover:bg-gray-100"
                    variant="outline"
                    onClick={() => navigate("/clean-similar")}
                >
                    <FileImage className="h-5 w-5"/>
                    <span>Clean similar images</span>
                </Button>
                <Button
                    className="w-full flex items-center justify-start gap-2 h-12 hover:bg-gray-100"
                    variant="outline"
                    onClick={() => navigate("/clean-large")}
                >
                    <HardDrive className="h-5 w-5"/>
                    <span>Clean large files</span>
                </Button>
                <Button
                    className="w-full flex items-center justify-start gap-2 h-12 mt-4 hover:bg-red-600/90"
                    variant="destructive"
                    onClick={() => navigate("/delete-files")}
                >
                    <Trash className="h-5 w-5"/>
                    <span>Delete</span>
                </Button>
            </CardContent>
        </Card>
    );
};

export default ActionsCard;