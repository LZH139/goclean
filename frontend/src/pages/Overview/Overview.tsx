import {useState, useEffect} from "react";
import {Card, CardContent, CardHeader, CardTitle} from "@/components/ui/card";
import ActionsCard from "./ActionsCard";
import "./Overview.css";
import {Graph} from "@/types/graph.ts";
import {formatFileSize} from "@/pages/untils/utils.tsx";
import CustomPieChart from "./CustomPieChart";
import {subscribeToScanCompletion} from "@/stores/scanStore.ts";

export default function OverviewPage() {
    const [isLoading, setIsLoading] = useState(true);
    const [errorState, setErrorState] = useState<{ isError: boolean; message: string }>({
        isError: false,
        message: "",
    });
    const [fileData, setFileData] = useState<Graph | null>(null);

    // 提取fetchStats为单独函数，避免代码重复
    const fetchStats = async () => {
        setIsLoading(true);

        try {
            const response = await fetch("/api/stats");
            if (!response.ok) {
                throw new Error("Failed to fetch file statistics");
            }

            const responseData = await response.json();

            if (responseData.error) {
                setErrorState({isError: true, message: responseData.error});
                setFileData(null);
            } else {
                const data = responseData.data;
                setErrorState({isError: false, message: ""});

                if (Array.isArray(data)) {
                    setFileData(data.length > 0 ? data[0] : null);
                } else {
                    setFileData(data);
                }
            }
        } catch (err) {
            setErrorState({isError: true, message: String(err)});
            setFileData(null);
            console.error("Error fetching stats:", err);
        } finally {
            setIsLoading(false);
        }
    };

    // 组件挂载时获取数据
    useEffect(() => {
        fetchStats();
    }, []);

    // 订阅扫描完成事件
    useEffect(() => {
        const unsubscribe = subscribeToScanCompletion(async () => {
            console.log("Scan completed, fetching /api/stats to refresh pie chart...");
            await fetchStats(); // 复用fetchStats函数
        });

        return () => {
            console.log("Unsubscribing from scan completion...");
            unsubscribe();
        };
    }, []);

    const formattedTotalSize = fileData ? formatFileSize(fileData.sizeInBytes) : "0 B";

    if (isLoading) {
        return (
            <div className="container mx-auto p-6">
                <h1 className="text-3xl font-bold mb-6">GoClean</h1>
                <div className="flex items-center justify-center min-h-[50vh]">
                    <p className="text-gray-500">Loading...</p>
                </div>
            </div>
        );
    }

    if (errorState.isError) {
        return (
            <div className="container mx-auto p-6">
                <h1 className="text-3xl font-bold mb-6">GoClean</h1>
                <div className="flex flex-col md:flex-row gap-6">
                    <Card className="w-full md:w-[70%]">
                        <CardContent>
                            <div className="h-64 w-full flex items-center justify-center">
                                <p className="text-red-500 font-medium">{errorState.message}</p>
                            </div>
                        </CardContent>
                    </Card>
                    <ActionsCard/>
                </div>
            </div>
        );
    }

    if (!fileData) {
        return (
            <div className="container mx-auto p-6">
                <h1 className="text-3xl font-bold mb-6">GoClean</h1>
                <div className="flex flex-col md:flex-row gap-6">
                    <Card className="w-full md:w-[70%]">
                        <CardContent>
                            <div className="h-64 w-full flex items-center justify-center">
                                <p className="text-gray-500">Please Scan</p>
                            </div>
                        </CardContent>
                    </Card>
                    <ActionsCard/>
                </div>
            </div>
        );
    }

    return (
        <div className="container mx-auto p-6">
            <h1 className="text-3xl font-bold mb-6">GoClean</h1>
            <div className="flex flex-col md:flex-row gap-6">
                <Card className="w-full md:w-[70%]">
                    <CardHeader
                        className="flex flex-col space-y-2 sm:flex-row sm:items-center sm:justify-between -mt-2.5"
                    >
                        <CardTitle className="text-lg">File Distribution</CardTitle>
                        <div className="text-sm text-gray-600">
                            <span className="mr-4">{fileData.files} files</span>
                            <span>{formattedTotalSize}</span>
                        </div>
                    </CardHeader>
                    <CardContent>
                        <CustomPieChart data={fileData.fileTypePieData}/>
                    </CardContent>
                </Card>
                <ActionsCard/>
            </div>
        </div>
    );
}