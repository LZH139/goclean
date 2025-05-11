import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Copy, FileSearch, FileImage, HardDrive, Trash, FolderTree } from "lucide-react";
import { useNavigate } from "react-router-dom";
import useScanStateStore from "../../stores/scanStore";
import { useEffect, useState } from "react";

const ActionsCard: React.FC = () => {
    const navigate = useNavigate();
    const { isScanning, progress, setScanning, setProgress, reset } = useScanStateStore();
    const [estimatedTime, setEstimatedTime] = useState<number>(0);

    // Format estimated time into days, hours, or minutes
    const formatEstimatedTime = (seconds: number): string => {
        if (seconds <= 0) return "";

        const days = Math.floor(seconds / (24 * 3600));
        const hours = Math.floor((seconds % (24 * 3600)) / 3600);
        const minutes = Math.floor((seconds % 3600) / 60);

        if (days > 0) {
            return `${days}d ${hours}h`;
        } else if (hours > 0) {
            return `${hours}h ${minutes}m`;
        } else {
            return `${minutes}m`;
        }
    };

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

    // Check scan status on component mount
    useEffect(() => {
        const checkInitialScanStatus = async () => {
            try {
                const response = await fetch("/api/scan-status");
                const data = await response.json();
                const scanData = data.data[0];
                const { scanning, processed, totalFiles, estimatedTime: timeLeft } = scanData;

                if (scanning) {
                    setScanning(true);
                    if (totalFiles > 0) {
                        const progressPercent = Math.min((processed / totalFiles) * 100, 100);
                        setProgress(progressPercent);
                        setEstimatedTime(timeLeft);
                    }
                } else {
                    reset();
                    setEstimatedTime(0);
                }
            } catch (error) {
                console.error("Failed to get initial scan status:", error);
                reset();
                setEstimatedTime(0);
            }
        };

        checkInitialScanStatus();
    }, [setScanning, setProgress, reset]);

    // Poll scan status while scanning
    useEffect(() => {
        let interval: NodeJS.Timeout;
        if (isScanning) {
            interval = setInterval(async () => {
                try {
                    const response = await fetch("/api/scan-status");
                    const data = await response.json();
                    const scanData = data.data[0];
                    const { scanning, processed, totalFiles, estimatedTime: timeLeft } = scanData;

                    if (totalFiles > 0) {
                        const progressPercent = Math.min((processed / totalFiles) * 100, 100);
                        setProgress(progressPercent);
                        setEstimatedTime(timeLeft);
                    }

                    if (!scanning) {
                        reset();
                        setEstimatedTime(0);
                    }
                } catch (error) {
                    console.error("Failed to get scan status:", error);
                    reset();
                    setEstimatedTime(0);
                }
            }, 1000); // Poll every second
        }

        return () => clearInterval(interval);
    }, [isScanning, setProgress, reset]);

    return (
        <Card className="w-full md:w-[30%] border-none shadow-none">
            <CardContent className="flex flex-col gap-4 pt-6">
                <Button
                    className="w-full flex items-center justify-between gap-2 h-12 relative overflow-hidden transition-colors"
                    variant="outline"
                    onClick={startScan}
                    disabled={isScanning}
                >
                    <div className="flex items-center gap-2">
                        <FileSearch className="h-5 w-5"/>
                        <span>{isScanning ? "Scanning..." : "Scan"}</span>
                    </div>
                    {isScanning && (
                        <>
                            <div
                                className="absolute inset-0 bg-gray-400 opacity-50 transition-all duration-300"
                                style={{clipPath: `inset(0 ${100 - progress}% 0 0)`}}
                            />
                            <span className="relative text-sm font-medium text-gray-700 z-10">
                                {formatEstimatedTime(estimatedTime)}
                            </span>
                        </>
                    )}
                </Button>
                <hr className="my-4 border-gray-200"/>
                <Button
                    className="w-full flex items-center justify-start gap-2 h-12 hover:bg-gray-100"
                    variant="outline"
                    onClick={() => navigate("/file-tree")}
                >
                    <FolderTree className="h-5 w-5"/>
                    <span>File Tree</span>
                </Button>
                <hr className="my-4 border-gray-200"/>
                <Button
                    className="w-full flex items-center justify-start gap-2 h-12 hover:bg-gray-100"
                    variant="outline"
                    onClick={() => navigate("/clean-same")}
                >
                    <Copy className="h-5 w-5"/>
                    <span>Same Files</span>
                </Button>
                <Button
                    className="w-full flex items-center justify-start gap-2 h-12 hover:bg-gray-100"
                    variant="outline"
                    onClick={() => navigate("/clean-similar")}
                >
                    <FileImage className="h-5 w-5"/>
                    <span>Similar Images</span>
                </Button>
                <Button
                    className="w-full flex items-center justify-start gap-2 h-12 hover:bg-gray-100"
                    variant="outline"
                    onClick={() => navigate("/clean-large")}
                >
                    <HardDrive className="h-5 w-5"/>
                    <span>Large Files</span>
                </Button>
                <hr className="my-4 border-gray-200"/>
                <Button
                    className="w-full flex items-center justify-start gap-2 h-12 hover:bg-red-600/90"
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