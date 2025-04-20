import {PieChart, Pie, Cell, ResponsiveContainer, Tooltip, Legend, TooltipProps} from "recharts";
import {useNavigate} from "react-router-dom";
import {COLORS, fileTypePieData} from "@/types/graph.ts";
import {formatFileSize} from "@/pages/untils/utils.tsx";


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

interface CustomPieChartProps {
    data: fileTypePieData[];
}

export default function CustomPieChart({data}: CustomPieChartProps) {
    const navigate = useNavigate();

    // 确保数据非空并按百分比降序排序
    const displayData = data && data.length > 0
        ? [...data].sort((a, b) => b.percentage - a.percentage)
        : [];


    const outerRadius = 150; // 调整为更小的数值，确保图表能完整显示
    const labelOffset = 15 * 5; // 减小标签偏移量

    const handlePieClick = (data: fileTypePieData) => {
        if (data && data.extension) {
            navigate("/files", {
                state: {
                    extension: data.extension,
                },
            });
        }
    };

    // 自定义标签渲染函数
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

    const handleLegendClick = (value: string) => {
        const selectedData = data.find((item) => item.extension === value);
        if (selectedData) {
            handlePieClick(selectedData);
        }
    };

    return (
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
    );
}