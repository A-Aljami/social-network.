"use client";

import React, { useState, useEffect, useRef } from "react";
import { useRouter } from "next/navigation";
import { Loader2, CheckCircle, XCircle, Bell } from "../components/icons";
import Link from "next/link";

interface Invitation {
  id: number;
  group_id: number;
  user_id: number;
  inviter_id: number;
  invited_at: string;
  status: string;
  group_name: string;
  inviter_name: string;
}

interface NotificationContent {
  group_id: number;
  group_name: string;
  inviter_id: number;
  inviter_name: string;
  invited_at: string;
  message?: string;
}

export default function Invitations() {
  const router = useRouter();
  const [invitations, setInvitations] = useState<Invitation[]>([]);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [successMessage, setSuccessMessage] = useState<string | null>(null);
  const [wsConnected, setWsConnected] = useState(false);
  const wsRef = useRef<WebSocket | null>(null);
  const [notificationCount, setNotificationCount] = useState(0);
  const reconnectTimeoutRef = useRef<NodeJS.Timeout | null>(null);

  useEffect(() => {
    fetchInvitations();
    connectToNotificationsWS();

    // Dispatch a custom event to reset invitations count in navbar
    const event = new CustomEvent('resetInvitationCount');
    document.dispatchEvent(event);

    // Handle visibility change to reconnect WebSocket when tab becomes visible
    const handleVisibilityChange = () => {
      if (document.visibilityState === 'visible') {
        if (!wsRef.current || wsRef.current.readyState !== WebSocket.OPEN) {
          console.log('Page became visible, reconnecting WebSocket');
          connectToNotificationsWS();
        }
        // Also refresh invitations when page becomes visible
        fetchInvitations();
      }
    };

    document.addEventListener('visibilitychange', handleVisibilityChange);

    return () => {
      // Cleanup WebSocket connection on unmount
      if (wsRef.current && wsRef.current.readyState === WebSocket.OPEN) {
        wsRef.current.close();
      }
      
      // Clear any pending reconnect timeout
      if (reconnectTimeoutRef.current) {
        clearTimeout(reconnectTimeoutRef.current);
      }
      
      document.removeEventListener('visibilitychange', handleVisibilityChange);
    };
  }, []);

  const connectToNotificationsWS = () => {
    // Close existing connection if any
    if (wsRef.current && wsRef.current.readyState === WebSocket.OPEN) {
      wsRef.current.close();
    }

    // Clear any pending reconnect timeout
    if (reconnectTimeoutRef.current) {
      clearTimeout(reconnectTimeoutRef.current);
      reconnectTimeoutRef.current = null;
    }

    const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
    const ws = new WebSocket(`ws://${backendUrl.replace(/^https?:\/\//, '')}/api/notifications/ws`);
    wsRef.current = ws;

    ws.onopen = () => {
      console.log("Notifications WebSocket connected");
      setWsConnected(true);
    };

    ws.onmessage = (event) => {
      try {
        const notification = JSON.parse(event.data);
        
        // Handle different notification types
        if (notification.type === "invitation") {
          handleInvitationNotification(notification.content as NotificationContent);
        } else if (notification.type === "connected") {
          console.log("Notification service connected:", notification.content);
        }
      } catch (err) {
        console.error("Error parsing notification:", err);
      }
    };

    ws.onerror = (error) => {
      console.error("WebSocket error:", error);
      setWsConnected(false);
    };

    ws.onclose = (event) => {
      console.log("Notifications WebSocket closed with code:", event.code);
      setWsConnected(false);
      
      // Try to reconnect after a delay, but only if the page is visible
      // and we're not closing intentionally (codes 1000 and 1001)
      if (document.visibilityState !== "hidden" && event.code !== 1000 && event.code !== 1001) {
        console.log("Scheduling WebSocket reconnection");
        reconnectTimeoutRef.current = setTimeout(() => {
          connectToNotificationsWS();
        }, 3000);
      }
    };
  };

  const handleInvitationNotification = (content: NotificationContent) => {
    console.log("Received invitation notification:", content);
    
    // Refetch all invitations to ensure we have the latest data
    fetchInvitations();
    
    // Increase notification count
    setNotificationCount(prev => prev + 1);
    
    // Show a success message
    const message = content.message || `You've been invited to join ${content.group_name}`;
    setSuccessMessage(message);
    
    // Clear success message after a delay
    setTimeout(() => {
      setSuccessMessage(null);
    }, 5000);
  };

  const fetchInvitations = async () => {
    try {
      setIsLoading(true);
      setError(null);
      
      const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
      
      const response = await fetch(`${backendUrl}/api/user/invitations`, {
        credentials: "include",
      });
      
      if (!response.ok) {
        if (response.status === 401) {
          // Unauthorized - redirect to login
          router.push('/login');
          return;
        }
        throw new Error(`HTTP error! Status: ${response.status}`);
      }
      
      const data = await response.json();
      // Ensure invitations is always an array
      setInvitations(Array.isArray(data) ? data : []);
      
    } catch (err) {
      console.error("Failed to fetch invitations:", err);
      // Only show error message if no invitations are loaded yet
      if (invitations.length === 0) {
        setError("Failed to load invitations. Please try again later.");
      }
    } finally {
      setIsLoading(false);
    }
  };

  const handleInvitationResponse = async (invitationId: number, status: 'accept' | 'decline') => {
    try {
      setIsLoading(true);
      setError(null);
      
      const backendUrl = process.env.NEXT_PUBLIC_BACKEND_URL || "http://localhost:8080";
      
      const response = await fetch(`${backendUrl}/api/invitations/${invitationId}/${status}`, {
        method: "POST",
        credentials: "include",
      });
      
      if (!response.ok) {
        const errorText = await response.text();
        throw new Error(errorText || `HTTP error! Status: ${response.status}`);
      }
      
      // Remove the responded invitation from the list
      setInvitations(prev => prev.filter(inv => inv.id !== invitationId));
      
      // Show success message
      setSuccessMessage(
        status === 'accept' 
          ? "You have successfully joined the group!" 
          : "Invitation declined."
      );
      
      // Clear success message after a delay
      setTimeout(() => {
        setSuccessMessage(null);
      }, 3000);
      
    } catch (err) {
      console.error(`Failed to ${status} invitation:`, err);
      setError(`Failed to ${status} invitation. Please try again.`);
    } finally {
      setIsLoading(false);
    }
  };

  if (isLoading && invitations.length === 0) {
    return (
      <div className="min-h-screen flex items-center justify-center">
        <Loader2 className="h-8 w-8 animate-spin text-gray-500" />
      </div>
    );
  }

  return (
    <div className="min-h-screen bg-gray-50">
      <div className="max-w-4xl mx-auto px-4 sm:px-6 lg:px-8 py-8">
        <div className="bg-white rounded-lg shadow-sm p-6 mb-8">
          <div className="flex items-center justify-between mb-4">
            <div className="flex items-center">
              <Bell className="h-6 w-6 text-indigo-600 mr-2" />
              <h1 className="text-2xl font-bold text-gray-900">Group Invitations</h1>
            </div>
            {wsConnected ? (
              <span className="text-xs bg-green-100 text-green-800 px-2 py-1 rounded-full flex items-center">
                <span className="w-2 h-2 bg-green-500 rounded-full mr-1"></span>
                Live
              </span>
            ) : (
              <span className="text-xs bg-gray-100 text-gray-800 px-2 py-1 rounded-full flex items-center">
                <span className="w-2 h-2 bg-gray-500 rounded-full mr-1"></span>
                Offline
              </span>
            )}
          </div>
          
          <p className="text-gray-600 mb-4">
            Review and respond to your group invitations
          </p>
          
          {error && (
            <div className="bg-red-100 border border-red-400 text-red-700 px-4 py-3 rounded relative mb-4">
              {error}
            </div>
          )}
          
          {successMessage && (
            <div className="bg-green-100 border border-green-400 text-green-700 px-4 py-3 rounded relative mb-4">
              {successMessage}
            </div>
          )}
          
          {invitations.length === 0 ? (
            <div className="text-center py-12 border rounded-lg bg-gray-50">
              <p className="text-gray-500 mb-4">You don't have any pending invitations</p>
              <Link
                href="/group"
                className="inline-flex items-center px-4 py-2 bg-indigo-600 text-white rounded-md hover:bg-indigo-700"
              >
                Browse Groups
              </Link>
            </div>
          ) : (
            <div className="divide-y">
              {invitations.map((invitation) => (
                <div key={invitation.id} className="py-6">
                  <div className="flex flex-col md:flex-row md:items-center md:justify-between">
                    <div className="mb-4 md:mb-0">
                      <h3 className="text-lg font-medium text-gray-900 mb-1">
                        {invitation.group_name}
                      </h3>
                      <p className="text-gray-600 text-sm">
                        Invited by {invitation.inviter_name} on {new Date(invitation.invited_at).toLocaleDateString()}
                      </p>
                    </div>
                    
                    <div className="flex space-x-3">
                      <button
                        onClick={() => handleInvitationResponse(invitation.id, 'accept')}
                        className="inline-flex items-center px-4 py-2 bg-green-600 text-white rounded-md hover:bg-green-700"
                        disabled={isLoading}
                      >
                        <CheckCircle className="h-5 w-5 mr-1" />
                        Accept
                      </button>
                      
                      <button
                        onClick={() => handleInvitationResponse(invitation.id, 'decline')}
                        className="inline-flex items-center px-4 py-2 bg-red-600 text-white rounded-md hover:bg-red-700"
                        disabled={isLoading}
                      >
                        <XCircle className="h-5 w-5 mr-1" />
                        Decline
                      </button>
                    </div>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>

        <div className="text-center">
          <Link
            href="/group"
            className="inline-flex items-center px-4 py-2 bg-gray-200 text-gray-800 rounded-md hover:bg-gray-300"
          >
            Back to Groups
          </Link>
        </div>
      </div>
    </div>
  );
} 