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

    // Fetch stats function to avoid code duplication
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

    // Fetch data on component mount
    useEffect(() => {
        fetchStats();
    }, []);

    // Subscribe to scan completion events
    useEffect(() => {
        const unsubscribe = subscribeToScanCompletion(async () => {
            console.log("Scan completed, fetching /api/stats to refresh pie chart...");
            await fetchStats();
        });

        return () => {
            console.log("Unsubscribing from scan completion...");
            unsubscribe();
        };
    }, []);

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
                            {!isLoading && !errorState.isError && fileData ? (
                                <>
                                    <span className="mr-4">{fileData.files} files</span>
                                    <span>{formatFileSize(fileData.sizeInBytes)}</span>
                                </>
                            ) : (
                                <span className="opacity-0">Placeholder</span>
                            )}
                        </div>
                    </CardHeader>
                    <CardContent>
                        <div className="h-[600px] w-full">
                            {isLoading ? (
                                <div className="flex items-center justify-center h-full">
                                    <p className="text-gray-500">Loading...</p>
                                </div>
                            ) : errorState.isError ? (
                                <div className="flex items-center justify-center h-full">
                                    <p className="text-red-500 font-medium">{errorState.message}</p>
                                </div>
                            ) : !fileData ? (
                                <div className="flex items-center justify-center h-full">
                                    <p className="text-gray-500">Please Scan</p>
                                </div>
                            ) : (
                                <CustomPieChart data={fileData.fileTypePieData} />
                            )}
                        </div>
                    </CardContent>
                </Card>
                <ActionsCard />
            </div>
        </div>
    );
}