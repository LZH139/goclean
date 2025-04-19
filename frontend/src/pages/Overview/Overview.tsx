import {useState, useEffect} from "react";
import {PieChart, Pie, Cell, ResponsiveContainer, Tooltip, Legend} from "recharts";
import {Button} from "@/components/ui/button";
import {Card, CardContent, CardHeader, CardTitle} from "@/components/ui/card";
import {Copy, FileSearch, FileImage, HardDrive, Trash} from "lucide-react";
import "./Overview.css";
import {useNavigate, NavigateFunction} from "react-router-dom";
import {COLORS, FileTypeInfo} from "@/types/graph.ts";
import {TooltipProps} from "recharts";
import {formatFileSize} from "@/pages/untils/utils.tsx";
import {Switch} from "@/components/ui/switch";

const CustomTooltip: React.FC<TooltipProps<number, string>> = ({active, payload}) => {
    if (active && payload && payload.length) {
        const data = payload[0].payload;

        return (
            <div className="bg-white rounded-lg shadow-lg border border-gray-200 px-4 py-3 text-sm text-gray-700">
                <p className="font-semibold text-base mb-1">{data.extension}</p>
                <div className="space-y-0.5">
                    <p>
                        <span className="font-medium">Files:</span> {data.files.toLocaleString()}
                    </p>
                    <p>
                        <span className="font-medium">Size:</span> {formatFileSize(data.sizeInBytes)}
                    </p>
                    <p>
                        <span className="font-medium">Share:</span> {data.percentage}%
                    </p>
                </div>
            </div>
        );
    }
    return null;
};

// Define the props interface for ActionsCard
interface ActionsCardProps {
    scanning: boolean;
    progress: number;
    handleScan: () => Promise<void>;
    navigate: NavigateFunction;
}

// Extracted ActionsCard component with proper type definitions
const ActionsCard: React.FC<ActionsCardProps> = ({scanning, progress, handleScan, navigate}) => (
    <Card className="w-full md:w-[30%]">
        <CardHeader>
            <CardTitle>Actions</CardTitle>
        </CardHeader>
        <CardContent className="flex flex-col gap-4">
            <Button
                className="w-full flex items-center justify-start gap-2 h-12 hover:bg-gray-100 transition-colors relative overflow-hidden"
                variant="outline"
                onClick={handleScan}
                disabled={scanning}
            >
                <FileSearch className="h-5 w-5"/>
                <span>{scanning ? `Scanning... ${progress.toFixed(0)}%` : "Scan"}</span>
                {scanning && (
                    <div
                        className="absolute inset-0 bg-gray-600 opacity-50"
                        style={{
                            width: `${progress}%`,
                            transition: "width 0.5s linear",
                        }}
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

export default function OverviewPage() {
    const [scanning, setScanning] = useState(false);
    const [progress, setProgress] = useState(0);
    const [fileData, setFileData] = useState<{
        files: number;
        sizeInBytes: number;
        fileInfos: FileTypeInfo[];
    } | null>(null);
    const [error, setError] = useState<string | null>(null);
    const [showAllFiles, setShowAllFiles] = useState(false);
    const navigate = useNavigate();

    const fetchStats = async () => {
        try {
            const response = await fetch("/api/stats");
            if (!response.ok) {
                throw new Error("Failed to fetch file statistics");
            }
            const data = await response.json();
            setFileData(data);
            setError(null);
        } catch (err) {
            setError("Error fetching file statistics. Please try again.");
            console.error("Error fetching stats:", err);
        }
    };

    useEffect(() => {
        fetchStats();
    }, []);

    const handleScan = async () => {
        try {
            const response = await fetch("/api/scan", {
                method: "POST",
                headers: {
                    "Content-Type": "application/json",
                },
            });
            const data = await response.json();

            if (response.status === 409) {
                console.warn(data.error);
                return;
            }

            if (data.success) {
                setScanning(true);
                setProgress(0);
            }
        } catch (error) {
            console.error("Failed to start scan:", error);
        }
    };

    const handlePieClick = (data: FileTypeInfo) => {
        if (data && data.extension) {
            navigate("/files", {
                state: {
                    extension: data.extension,
                },
            });
        }
    };

    useEffect(() => {
        let interval: number;

        if (scanning) {
            interval = window.setInterval(async () => {
                try {
                    const response = await fetch("/api/status");
                    const data = await response.json();

                    if (!data.scanning) {
                        setScanning(false);
                        setProgress(100);
                        clearInterval(interval);
                        // Refetch stats after scan completes
                        await fetchStats();
                        return;
                    }

                    const progressPercentage = data.totalFiles > 0 ? (data.processed / data.totalFiles) * 100 : 0;
                    setProgress(Math.min(progressPercentage, 100));
                } catch (error) {
                    console.error("Failed to get scan status:", error);
                    setScanning(false);
                    clearInterval(interval);
                }
            }, 500); // Poll every 500ms
        }

        return () => {
            if (interval) {
                clearInterval(interval);
            }
        };
    }, [scanning]);

    // Get display data based on toggle state
    const getDisplayData = () => {
        if (!fileData) return [];

        if (showAllFiles) {
            // Sort by percentage for consistency with top 10 view
            return [...fileData.fileInfos]
                .sort((a, b) => b.percentage - a.percentage);
        } else {
            // Sort by percentage and take top 10
            return [...fileData.fileInfos]
                .sort((a, b) => b.percentage - a.percentage)
                .slice(0, 10);
        }
    };

    const displayData = getDisplayData();

    // Fixed chart dimensions regardless of data count
    const outerRadius = 150;
    const labelOffset = 15 * 5; // Fixed label offset

    const formattedTotalSize = fileData ? formatFileSize(fileData.sizeInBytes) : "0 B";

    // 自定义标签和线条渲染
    const renderCustomizedLabel = ({
                                       cx,
                                       cy,
                                       midAngle,
                                       outerRadius,
                                       name,
                                       percentage,
                                       index,
                                   }: {
        cx: number;
        cy: number;
        midAngle: number;
        outerRadius: number;
        name: string;
        percentage: number;
        index: number;
    }) => {
        // Skip labels for items with very small percentages to prevent overcrowding
        if (percentage < 1.0 && displayData.length > 15) {
            return null;
        }

        const RADIAN = Math.PI / 180;
        // 线条起点（饼图边缘）
        const startRadius = outerRadius;
        const startX = cx + startRadius * Math.cos(-midAngle * RADIAN);
        const startY = cy + startRadius * Math.sin(-midAngle * RADIAN);
        // 线条终点（标签位置）
        const endRadius = outerRadius + labelOffset;
        const endX = cx + endRadius * Math.cos(-midAngle * RADIAN);
        const endY = cy + endRadius * Math.sin(-midAngle * RADIAN);

        return (
            <g>
                {/* 自定义线条 */}
                <line
                    x1={startX}
                    y1={startY}
                    x2={endX}
                    y2={endY}
                    stroke={COLORS[index % COLORS.length]}
                    strokeWidth={1}
                    fill="none"
                />
                {/* 标签 */}
                <text
                    x={endX}
                    y={endY}
                    fill={COLORS[index % COLORS.length]}
                    textAnchor={endX > cx ? "start" : "end"}
                    dominantBaseline="central"
                    fontSize={12}
                    style={{
                        backgroundColor: "rgba(255, 255, 255, 0.8)",
                        padding: "2px 4px",
                        borderRadius: "3px",
                    }}
                >
                    {`${name} ${percentage.toFixed(1)}%`}
                </text>
            </g>
        );
    };

    // 图例点击处理
    const handleLegendClick = (value: string) => {
        const selectedData = fileData?.fileInfos.find((item) => item.extension === value);
        if (selectedData) {
            handlePieClick(selectedData);
        }
    };

    // Loading state
    if (!fileData && !error) {
        return (
            <div className="container mx-auto p-6">
                <h1 className="text-3xl font-bold mb-6">GoClean</h1>
                <div className="flex items-center justify-center min-h-[50vh]">
                    <p className="text-gray-500">Loading...</p>
                </div>
            </div>
        );
    }

    // Error or empty data state
    if (error || (fileData && fileData.fileInfos.length === 0)) {
        return (
            <div className="container mx-auto p-6">
                <h1 className="text-3xl font-bold mb-6">GoClean</h1>
                <div className="flex flex-col md:flex-row gap-6">
                    <Card className="w-full md:w-[70%]">
                        <CardContent>
                            <div className="h-[600px] w-full flex items-center justify-center">
                                {error ? (
                                    <p className="text-red-500 font-medium">{error}</p>
                                ) : (
                                    <p className="text-gray-500">Please Scan</p>
                                )}
                            </div>
                        </CardContent>
                    </Card>
                    <ActionsCard
                        scanning={scanning}
                        progress={progress}
                        handleScan={handleScan}
                        navigate={navigate}
                    />
                </div>
            </div>
        );
    }

    // Main content with data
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
                            <span className="mr-4">{fileData!.files.toLocaleString()} files</span>
                            <span>{formattedTotalSize}</span>
                        </div>
                    </CardHeader>
                    <CardContent>
                        <div className="h-[600px] w-full">
                            <ResponsiveContainer width="100%" height="100%" className="no-focus">
                                <PieChart>
                                    <Pie
                                        data={displayData}
                                        cx="50%"
                                        cy="50%"
                                        labelLine={false}
                                        label={renderCustomizedLabel}
                                        outerRadius={outerRadius}
                                        dataKey="percentage"
                                        nameKey="extension"
                                        onClick={handlePieClick}
                                        isAnimationActive={true}
                                        cursor="pointer"
                                    >
                                        {displayData.map((_, index) => (
                                            <Cell
                                                key={`cell-${index}`}
                                                fill={COLORS[index % COLORS.length]}
                                                stroke="none"
                                            />
                                        ))}
                                    </Pie>
                                    <Tooltip content={<CustomTooltip/>} cursor={{fill: "transparent"}}/>
                                    <Legend
                                        layout="vertical"
                                        align="right"
                                        verticalAlign="middle"
                                        wrapperStyle={{
                                            paddingLeft: 20,
                                            maxHeight: "400px",
                                            overflowY: "auto",
                                            fontSize: "18px",
                                            paddingRight: "10px",
                                        }}
                                        formatter={(value) => (
                                            <span
                                                className="text-sm hover:text-blue-600 transition-colors cursor-pointer"
                                                onClick={() => handleLegendClick(value)}
                                            >
                                                {value}
                                            </span>
                                        )}
                                    />
                                </PieChart>
                            </ResponsiveContainer>
                        </div>

                        {/* Toggle switch for displaying Top 10 / All files */}
                        <div className="flex items-center justify-end space-x-2 mt-2">
                            <span className="text-sm text-gray-600">Top 10</span>
                            <Switch
                                checked={showAllFiles}
                                onCheckedChange={setShowAllFiles}
                            />
                            <span className="text-sm text-gray-600">All</span>
                        </div>
                    </CardContent>
                </Card>
                <ActionsCard
                    scanning={scanning}
                    progress={progress}
                    handleScan={handleScan}
                    navigate={navigate}
                />
            </div>
        </div>
    );
}